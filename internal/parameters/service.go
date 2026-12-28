// Licensed to the Apache Software Foundation (ASF) under one or more
// contributor license agreements. See the NOTICE file distributed
// with this work for additional information regarding copyright
// ownership. The ASF licenses this file to You under the Apache
// License, Version 2.0 (the "License"); you may not use this file
// except in compliance with the License. You may obtain a copy of the
// License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or
// implied. See the License for the specific language governing
// permissions and limitations under the License.

// Package parameters changes database parameters (GUCs) in the whole cluster. It
// says what gpconfig would do, lets package operations run it, and reads the
// result back from the servers. It never restarts the database.
package parameters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/apache/cloudberry-command-center/internal/config"
	"github.com/apache/cloudberry-command-center/internal/operations"
)

// kindChange is in the state files, so keep the name.
const kindChange = "parameter-change"

// ErrDisabled is returned while the changes are off.
var ErrDisabled = errors.New("changing parameters is off; set cluster_operations.enabled and cluster_operations.parameter_edit_enabled in the config file to turn it on")

const restartCommand = "gpstop -ar"

// Values are the ones in the configuration files. Nil means "not set".
type Values struct {
	Coordinator *string `json:"coordinator"`
	Segments    *string `json:"segments"`
}

func (v Values) String() string {
	if same(v.Coordinator, v.Segments) {
		return text(v.Segments)
	}
	return fmt.Sprintf("coordinator %s, segments %s", text(v.Coordinator), text(v.Segments))
}

func (v Values) of(content int) *string {
	if content == -1 {
		return v.Coordinator
	}
	return v.Segments
}

// Request says which values a parameter shall have in the files.
type Request struct {
	Name string `json:"name"`
	Values
}

// Current is a parameter as it is now.
type Current struct {
	Parameter Parameter  `json:"parameter"`
	Effect    string     `json:"effect"`
	Instances []Instance `json:"instances"`
	Values    Values     `json:"values"`
	// Mixed is set when the segments have different values. Values has one of them.
	Mixed bool `json:"mixed"`
}

// Preview says what would happen now.
type Preview struct {
	operations.Preview
	Current
	// New are the values as they go into the files.
	New Values `json:"new"`
}

// Change is one in the history.
type Change struct {
	ID       string           `json:"id"`
	Name     string           `json:"name"`
	User     string           `json:"user"`
	Reason   string           `json:"reason"`
	State    operations.State `json:"state"`
	Message  string           `json:"message"`
	Started  time.Time        `json:"started"`
	Finished *time.Time       `json:"finished"`
	Old      Values           `json:"old"`
	New      Values           `json:"new"`
	// Mixed is set when the segments had different values before. gpconfig
	// cannot bring them back.
	Mixed bool `json:"mixed"`
}

// Waiting is a parameter that needs a restart.
type Waiting struct {
	Name      string     `json:"name"`
	Default   string     `json:"default"`
	Instances []Instance `json:"instances"`
}

// Overview is what the page shows besides the parameters.
type Overview struct {
	Enabled bool `json:"enabled"`
	// Editable are the names that can be changed.
	Editable []string  `json:"editable"`
	Waiting  []Waiting `json:"waiting"`
	// WaitingError says why Waiting is not known.
	WaitingError   string   `json:"waitingError"`
	RestartCommand string   `json:"restartCommand"`
	Changes        []Change `json:"changes"`
}

// runner is the part of operations.Service that is needed here.
type runner interface {
	Busy(kind string) string
	List() []operations.Operation
	Log(id string, offset int64) (operations.LogPart, error)
}

// Service makes the previews and checks the results.
type Service struct {
	enabled bool
	runner  runner
	// changed is called after each change, also after a failed one.
	changed func()

	// The functions below talk to the database; tests replace them.
	connect func(ctx context.Context) (database, error)
	try     func(ctx context.Context, name, value string) (refused string, err error)
	// settle is how long a check waits until the servers have read the files.
	settle, interval time.Duration
}

// NewService creates a Service for the coordinator behind pg and registers its
// kind of operation.
func NewService(cfg config.ClusterOperationsConfig, pg config.PGConfig, ops *operations.Service, changed func()) *Service {
	s := &Service{
		enabled: cfg.Enabled && cfg.ParameterEditEnabled, runner: ops, changed: changed,
		connect: func(ctx context.Context) (database, error) { return connect(ctx, pg, nil) },
		try:     func(ctx context.Context, name, value string) (string, error) { return try(ctx, pg, name, value) },
		settle:  15 * time.Second, interval: time.Second,
	}
	ops.Register(operations.Kind{Name: kindChange, Locks: []operations.Lock{operations.LockTopology}, Check: s.check})
	return s
}

// Kind returns the kind of operation of a change.
func (s *Service) Kind() string { return kindChange }

// Enabled tells if changes can start.
func (s *Service) Enabled() bool { return s.enabled }

// Overview returns the state for the page.
func (s *Service) Overview(ctx context.Context) Overview {
	overview := Overview{Enabled: s.enabled, Editable: allowed, Waiting: []Waiting{}, RestartCommand: restartCommand, Changes: []Change{}}
	states, err := s.states(ctx, "")
	if err != nil {
		overview.WaitingError = err.Error()
	}
	for _, st := range states {
		overview.Waiting = append(overview.Waiting, Waiting{Name: st.Name, Default: st.Default, Instances: st.Instances})
	}
	for _, op := range s.runner.List() {
		var p params
		if op.Kind != kindChange || json.Unmarshal(op.Params, &p) != nil {
			continue
		}
		overview.Changes = append(overview.Changes, Change{
			ID: op.ID, Name: p.Name, User: op.User, Reason: op.Reason, State: op.State, Message: op.Message,
			Started: op.Started, Finished: op.Finished, Old: p.Old, New: p.New, Mixed: p.Mixed,
		})
	}
	return overview
}

// Get returns one parameter that can be changed.
func (s *Service) Get(ctx context.Context, name string) (Current, error) {
	db, err := s.connect(ctx)
	if err != nil {
		return Current{}, unavailable(err)
	}
	defer db.Close()
	st, err := get(ctx, db, name)
	return st.current(), err
}

func get(ctx context.Context, db database, name string) (state, error) {
	if !Editable(name) {
		return state{}, invalid("%s cannot be changed in Command Center. Only parameters that cannot run code, open the server or cut off the segments can be. Use gpconfig on the coordinator host.", name)
	}
	states, err := db.States(ctx, name)
	if err != nil {
		return state{}, unavailable(err)
	}
	if len(states) == 0 || len(states[0].Instances) < 2 || states[0].Instances[0].Content != -1 {
		return state{}, invalid("This cluster has no parameter %s.", name)
	}
	return states[0], nil
}

func (st state) current() Current {
	c := Current{Parameter: st.Parameter, Effect: st.Effect(), Instances: st.Instances}
	if len(st.Instances) > 0 {
		c.Values.Coordinator = st.Instances[0].File
		c.Values.Segments, c.Mixed = common(st.Instances[1:])
	}
	return c
}

func (s *Service) states(ctx context.Context, name string) ([]state, error) {
	db, err := s.connect(ctx)
	if err != nil {
		return nil, unavailable(err)
	}
	defer db.Close()
	states, err := db.States(ctx, name)
	if err != nil {
		return nil, unavailable(err)
	}
	return states, nil
}

// params are kept with an operation, for its check and for the history.
type params struct {
	Name  string `json:"name"`
	Old   Values `json:"old"`
	New   Values `json:"new"`
	Mixed bool   `json:"mixed"`
}

// Prepare says what the request would do, and how. A start calls it again and
// compares the hash, so a change that somebody else made meanwhile is noticed.
func (s *Service) Prepare(ctx context.Context, req Request) (Preview, operations.Spec, error) {
	fail := func(err error) (Preview, operations.Spec, error) { return Preview{}, operations.Spec{}, err }
	db, err := s.connect(ctx)
	if err != nil {
		return fail(unavailable(err))
	}
	defer db.Close()
	st, err := get(ctx, db, req.Name)
	if err != nil {
		return fail(err)
	}
	wanted, err := st.normalize(req.Values)
	if err != nil {
		return fail(err)
	}
	preview := Preview{Current: st.current(), New: wanted}
	block := func(format string, args ...any) {
		preview.Blockers = append(preview.Blockers, fmt.Sprintf(format, args...))
	}
	warn := func(format string, args ...any) {
		preview.Warnings = append(preview.Warnings, fmt.Sprintf(format, args...))
	}
	if !s.enabled {
		block("Changing parameters is off. Set cluster_operations.enabled and cluster_operations.parameter_edit_enabled in the config file, and restart Command Center.")
	}
	if busy := s.runner.Busy(kindChange); busy != "" {
		block("%s", busy)
	}

	unchanged := true
	for _, i := range st.Instances {
		if i.other != "" {
			block("%s is set in %s on %s. gpconfig changes only postgresql.conf. If it was set with ALTER SYSTEM, use ALTER SYSTEM RESET there first.", st.Name, i.other, i.name())
		}
		unchanged = unchanged && same(i.File, wanted.of(i.Content))
	}
	if unchanged {
		warn("The files of the coordinator and of all primaries have this already. Run it again only if an earlier change failed on a mirror or on the standby.")
	}
	problem, err := s.refused(ctx, db, st, wanted)
	if err != nil {
		return fail(err)
	}
	if problem != "" {
		block("%s", problem)
	}

	if wanted.Coordinator == nil && wanted.Segments == nil {
		preview.Changes = append(preview.Changes, fmt.Sprintf("Remove %s from postgresql.conf of the coordinator, the standby, and all primaries and mirrors.", st.Name))
	} else {
		preview.Changes = append(preview.Changes, fmt.Sprintf("Write %s to postgresql.conf of the coordinator, the standby, and all primaries and mirrors: %s.", st.Name, wanted))
	}
	if wanted.Coordinator == nil || wanted.Segments == nil {
		preview.Changes = append(preview.Changes, fmt.Sprintf("Where it is not set, the server uses its default: %s.", st.Default))
	}
	preview.Changes = append(preview.Changes, "Reload the configuration files on all hosts. This also takes over what somebody edited by hand and did not reload yet.")
	switch preview.Effect {
	case EffectRestart:
		preview.Changes = append(preview.Changes, "The new value waits for a restart. Command Center does not restart the database.")
		warn("If the hosts cannot provide what the new value needs, for example memory, the database does not start. gpconfig needs a running database, so you would have to correct postgresql.conf on every host by hand.")
	case EffectSession:
		preview.Changes = append(preview.Changes, "Only new sessions use the new value.")
	default:
		preview.Changes = append(preview.Changes, "The new value is used after the reload, except by sessions that have set their own.")
	}
	if st.session() && !same(wanted.Coordinator, wanted.Segments) {
		warn("The coordinator sends its value to the segments with every session, so a different value on the segments has no effect on queries.")
	}
	overrides, err := db.Overrides(ctx, st.Name)
	if err != nil {
		return fail(unavailable(err))
	}
	if len(overrides) > 0 {
		warn("Roles or databases have a value of their own, which wins: %s.", strings.Join(overrides, "; "))
	}

	steps := st.steps(wanted)
	for _, step := range steps {
		preview.Commands = append(preview.Commands, step.Command())
	}
	files := make([]*string, len(st.Instances))
	for n, i := range st.Instances {
		files[n] = i.File
	}
	preview.Hash = operations.Hash([]any{st.Name, wanted, files, preview.Commands})

	data, err := json.Marshal(params{Name: st.Name, Old: preview.Values, New: wanted, Mixed: preview.Mixed})
	if err != nil {
		return fail(err)
	}
	before := preview.Values.String()
	if preview.Mixed {
		before = "different values on the segments"
	}
	return preview, operations.Spec{
		Title: "Change " + st.Name, Target: fmt.Sprintf("%s: %s -> %s", st.Name, before, wanted), Steps: steps, Params: data,
	}, nil
}

func (st state) normalize(values Values) (Values, error) {
	for _, value := range []**string{&values.Coordinator, &values.Segments} {
		if *value == nil {
			continue
		}
		normal, err := st.Normalize(**value)
		if err != nil {
			return Values{}, err
		}
		*value = &normal
	}
	return values, nil
}

// refused says why the values cannot work although each one is valid.
func (s *Service) refused(ctx context.Context, db database, st state, wanted Values) (string, error) {
	switch st.Name {
	case "gp_default_storage_options":
		if !same(wanted.Coordinator, wanted.Segments) {
			return "gp_default_storage_options must be the same on the coordinator and the segments.", nil
		}
	case "max_connections", "superuser_reserved_connections":
		problem, err := s.connectionLimits(ctx, db, st, wanted)
		if problem != "" || err != nil {
			return problem, err
		}
	}
	if !st.session() {
		if st.Type == "string" {
			return st.Name + " is a text that Command Center cannot try out before.", nil
		}
		return "", nil
	}
	tried := map[string]bool{}
	for _, value := range []*string{wanted.Coordinator, wanted.Segments} {
		if value == nil || tried[*value] {
			continue
		}
		tried[*value] = true
		answer, err := s.try(ctx, st.Name, *value)
		if err != nil {
			return "", unavailable(err)
		}
		if answer != "" {
			return "A test session with this value failed: " + answer, nil
		}
	}
	return "", nil
}

// connectionLimits checks what gpconfig and the start of a server check.
func (s *Service) connectionLimits(ctx context.Context, db database, st state, wanted Values) (string, error) {
	number := func(value *string, other string) int {
		if value == nil {
			value = &other
		}
		n, _ := strconv.ParseFloat(*value, 64)
		return int(n)
	}
	coordinator, segments := number(wanted.Coordinator, st.Default), number(wanted.Segments, st.Default)
	if st.Name == "max_connections" && wanted.Coordinator != nil && wanted.Segments != nil && segments <= coordinator {
		return "gpconfig wants max_connections to be higher on the segments than on the coordinator.", nil
	}
	partner := "superuser_reserved_connections"
	if st.Name == partner {
		partner = "max_connections"
	}
	others, err := db.States(ctx, partner)
	if err != nil {
		return "", unavailable(err)
	}
	if len(others) == 0 {
		return "", nil
	}
	for _, i := range others[0].Instances {
		mine, theirs := segments, number(i.File, others[0].Default)
		if i.Content == -1 {
			mine = coordinator
		}
		if st.Name != "max_connections" {
			mine, theirs = theirs, mine
		}
		if theirs >= mine {
			return fmt.Sprintf("The server would not start: max_connections (%d) must be higher than superuser_reserved_connections (%d) on %s.", mine, theirs, i.name()), nil
		}
	}
	return "", nil
}

const noCancel = "Stopping it in the middle would leave different values on the hosts. It ends in some seconds."

// steps are the runs of gpconfig, and the reload.
func (st state) steps(wanted Values) []operations.Step {
	config := func(title string, args ...string) operations.Step {
		return operations.Step{Title: title, Program: "gpconfig", Args: args, NoCancel: noCancel}
	}
	remove := config("Remove the value", "-r", st.Name)
	var steps []operations.Step
	switch coordinator, segments := wanted.Coordinator, wanted.Segments; {
	case coordinator == nil && segments == nil:
		steps = append(steps, remove)
	case segments == nil:
		steps = append(steps, remove, config("Write the value of the coordinator", "-c", st.Name, "-v", st.argument(*coordinator), "--coordinatoronly"))
	case coordinator == nil:
		value := st.quoted(*segments)
		steps = append(steps, remove, config("Write the value of the segments", "-c", st.Name, "-P", value, "-M", value))
	case *coordinator == *segments:
		steps = append(steps, config("Write the value", "-c", st.Name, "-v", st.argument(*segments)))
	default:
		steps = append(steps, config("Write the values", "-c", st.Name, "-v", st.argument(*segments), "-m", st.argument(*coordinator)))
	}
	return append(steps, operations.Step{Title: "Reload the configuration files", Program: "gpstop", Args: []string{"-u"}, NoCancel: noCancel})
}

// check reads the values back. gpconfig ends with exit code 0 even when it
// could not write some files.
func (s *Service) check(ctx context.Context, op operations.Operation) (operations.Result, error) {
	defer s.changed()
	var p params
	if err := json.Unmarshal(op.Params, &p); err != nil {
		return operations.Result{}, err
	}
	log, err := s.runner.Log(op.ID, -1)
	if err != nil {
		return operations.Result{}, err
	}
	var problems []string
	for line := range strings.Lines(log.Text) {
		if _, problem, found := strings.Cut(line, "[ERROR]:-"); found && strings.Contains(problem, "failed updating") {
			problems = append(problems, "gpconfig: "+strings.TrimSpace(problem))
		}
	}
	var instances []Instance
	var differences []string
	for deadline := time.Now().Add(s.settle); ; {
		states, err := s.states(ctx, p.Name)
		if err != nil {
			return operations.Result{}, err
		}
		if len(states) == 0 {
			return operations.Result{}, fmt.Errorf("there is no parameter %s", p.Name)
		}
		instances, differences = states[0].Instances, nil
		for _, i := range instances {
			switch want := p.New.of(i.Content); {
			case !same(i.File, want):
				differences = append(differences, fmt.Sprintf("In the file of %s: found %s, expected %s.", i.name(), text(i.File), text(want)))
			case !i.applied && !i.Pending:
				differences = append(differences, fmt.Sprintf("The server of %s does not accept %s.", i.name(), text(want)))
			}
		}
		if len(differences) == 0 || time.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return operations.Result{}, ctx.Err()
		case <-time.After(s.interval):
		}
	}
	right := len(instances) - len(differences)
	problems = append(problems, differences...)
	if len(problems) == 0 {
		result := operations.Result{OK: true, Message: fmt.Sprintf("The coordinator and %d segments have the value.", len(instances)-1)}
		for _, i := range instances {
			if i.Pending {
				result.Message += " It waits for a restart of the database."
				result.NextSteps = []string{"Restart the database by hand at a quiet time: " + restartCommand}
				break
			}
		}
		return result, nil
	}
	const shown = 10
	if more := len(problems) - shown; more > 0 {
		problems = append(problems[:shown], fmt.Sprintf("There are %d more.", more))
	}
	return operations.Result{
		Message:   fmt.Sprintf("%d of the %d servers that can be asked have the value. %s", right, len(instances), strings.Join(problems, " ")),
		NextSteps: []string{"Correct the cause and make the change again, or go back to the old value in the list of changes. Until then the servers can work with different values."},
	}, nil
}
