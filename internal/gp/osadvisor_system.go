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

// Host service checks: process limits, transparent huge pages, SELinux,
// systemd RemoveIPC, sshd and time sync.

package gp

import (
	"fmt"
	"strconv"
	"strings"
)

func osProcessLimitCheck(hosts []*osAdvisorHost, name string, softTarget, hardTarget int64, unlimitedTarget bool) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		softText := host.Values["limits."+name+".soft"]
		hardText := host.Values["limits."+name+".hard"]
		if softText == "" || hardText == "" {
			unknown++
			continue
		}
		softOK := limitMeets(softText, softTarget, unlimitedTarget)
		hardOK := limitMeets(hardText, hardTarget, unlimitedTarget)
		if !softOK || !hardOK {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: fmt.Sprintf("soft=%s hard=%s", softText, hardText)})
	}
	title := "Process limit: " + name
	recommended := fmt.Sprintf("soft ≥ %d; hard ≥ %d", softTarget, hardTarget)
	if unlimitedTarget {
		recommended = "soft = unlimited; hard = unlimited"
	}
	check := ConfigAdvisorCheck{
		ID: "os.limit." + name, Setting: "process limit " + name,
		Title: title, Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts below target", failed, len(hosts)),
		Recommended: recommended,
		Reason:      "Values are read from /proc/<postgres-pid>/limits so PAM overrides are included.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		if unlimitedTarget {
			check.Fix = fmt.Sprintf("* soft %s unlimited\n* hard %s unlimited", name, name)
		} else {
			check.Fix = fmt.Sprintf("* soft %s %d\n* hard %s %d", name, softTarget, name, hardTarget)
		}
	}
	return check
}

func limitMeets(text string, target int64, unlimitedTarget bool) bool {
	if text == "unlimited" {
		return true
	}
	value, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return false
	}
	if unlimitedTarget {
		return value < 0
	}
	return value >= target
}

func osTHPCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		value := host.Values["transparent_hugepage.enabled"]
		if value == "" {
			unknown++
			continue
		}
		if value != "never" {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: value})
	}
	check := ConfigAdvisorCheck{
		ID: "os.thp", Setting: "transparent_hugepage.enabled",
		Title: "Transparent Huge Pages", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts have THP enabled", failed, len(hosts)),
		Recommended: "never",
		Reason:      "THP degrades Cloudberry performance and should be deactivated.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "grubby --update-kernel=ALL --args=\"transparent_hugepage=never\""
	}
	return check
}

func osSELinuxCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		value := host.Values["selinux"]
		if value == "" {
			unknown++
			continue
		}
		if value == "enforcing" {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: value})
	}
	check := ConfigAdvisorCheck{
		ID: "os.selinux", Setting: "SELinux",
		Title: "SELinux mode", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts enforcing", failed, len(hosts)),
		Recommended: "disabled or permissive; enforcing requires tested unconfined access",
		Reason:      "Cloudberry requires SELinux disabled, permissive, or explicitly configured for unconfined access.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "Set SELINUX=disabled in /etc/selinux/config, then reboot."
	}
	return check
}

func osRemoveIPCCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		value := host.Values["removeipc"]
		if value == "" {
			unknown++
			continue
		}
		if value != "no" {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: value})
	}
	check := ConfigAdvisorCheck{
		ID: "os.removeipc", Setting: "RemoveIPC",
		Title: "systemd RemoveIPC", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts RemoveIPC=yes", failed, len(hosts)),
		Recommended: "RemoveIPC=no",
		Reason:      "RemoveIPC=yes can remove Cloudberry IPC objects at logout and break gpinitsystem.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "Edit /etc/systemd/logind.conf: RemoveIPC=no\nThen restart systemd-logind or reboot."
	}
	return check
}

func osSSHDCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	failed, unknown := 0, 0
	details := make([]ConfigAdvisorDetail, 0, len(hosts))
	for _, host := range hosts {
		startups := host.Values["sshd.maxstartups"]
		sessions := host.Values["sshd.maxsessions"]
		if startups == "" || sessions == "" {
			unknown++
			continue
		}
		if maxStartupsValue(startups) < 200 || maxSessionsValue(sessions) < 200 {
			failed++
		}
		details = append(details, ConfigAdvisorDetail{Label: host.Hostname, Value: fmt.Sprintf("MaxStartups=%s MaxSessions=%s", startups, sessions)})
	}
	check := ConfigAdvisorCheck{
		ID: "os.sshd", Setting: "sshd MaxStartups/MaxSessions",
		Title: "SSH connection thresholds", Severity: osSeverityFromCounts(failed, unknown, len(hosts)),
		Current:     fmt.Sprintf("%d/%d hosts below recommended thresholds", failed, len(hosts)),
		Recommended: "MaxStartups ≥ 200; MaxSessions ≥ 200",
		Reason:      "Large or cloud deployments need enough SSH concurrency for Cloudberry management utilities.",
		DocURL:      osAdvisorDocsURL, Details: details,
	}
	if failed > 0 {
		check.Fix = "sshd_config:\nMaxStartups 200\nMaxSessions 200\nThen restart sshd."
	}
	return check
}

func maxStartupsValue(value string) int {
	last := value
	if strings.Contains(value, ":") {
		parts := strings.Split(value, ":")
		last = parts[len(parts)-1]
	}
	parsed, err := strconv.Atoi(last)
	if err != nil {
		return 0
	}
	return parsed
}

func maxSessionsValue(value string) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}

func osNTPCheck(hosts []*osAdvisorHost) ConfigAdvisorCheck {
	okCount, unknown := 0, 0
	for _, host := range hosts {
		switch host.Values["ntp.synchronized"] {
		case "true":
			okCount++
		default:
			unknown++
		}
	}
	if unknown == len(hosts) {
		return ConfigAdvisorCheck{
			ID: "os.ntp", Setting: "NTP synchronization",
			Title: "Clock synchronization", Severity: "unknown",
			Current:     "not readable from the agent",
			Recommended: "chrony/ntpd or systemd-timesyncd active and synchronized",
			Reason:      "The agent could not determine NTP sync state from the files available in this container.",
			DocURL:      osAdvisorDocsURL,
		}
	}
	severity := "ok"
	if unknown > 0 {
		severity = "unknown"
	}
	return ConfigAdvisorCheck{
		ID: "os.ntp", Setting: "NTP synchronization",
		Title: "Clock synchronization", Severity: severity,
		Current:     fmt.Sprintf("%d/%d hosts report synchronized", okCount, len(hosts)),
		Recommended: "chrony/ntpd or systemd-timesyncd active and synchronized",
		Reason:      "NTP keeps cluster clocks accurate for data integrity.",
		DocURL:      osAdvisorDocsURL,
	}
}
