package config

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	sandboxOwnerReason          = "host sandbox defaults and memory limits belong to the machine, so only ~/.scoring-stage/config.toml may set them"
	maxSandboxCPUs              = 1024
	maxSandboxMemoryBytes       = int64(1) << 50
	mib                   int64 = 1 << 20
	gib                   int64 = 1 << 30
)

var (
	sandboxKeys     = []string{"cpus", "memory", "disk", "max_total_memory"}
	memoryPattern   = regexp.MustCompile(`^([1-9][0-9]{0,6})([mgMG])$`)
	rootDiskPattern = regexp.MustCompile(`^[1-9][0-9]{0,3}g$`)
)

type SandboxSettings struct {
	CPUs                *int
	Memory              string
	MemoryBytes         int64
	Disk                string
	MaxTotalMemory      string
	MaxTotalMemoryBytes int64
}

func CheckCPUs(cpus int) error {
	if cpus < 1 || cpus > maxSandboxCPUs {
		return errorf("cpus must be a whole number from 1 to %d, not %d", maxSandboxCPUs, cpus)
	}
	return nil
}

func CheckDiskSize(text string) error {
	if !rootDiskPattern.MatchString(text) {
		return errorf("give the root disk's size in whole gigabytes, such as 40g, not %s", strconv.QuoteToASCII(text))
	}
	return nil
}

func ParseMemory(text string) (string, int64, error) {
	match := memoryPattern.FindStringSubmatch(text)
	if match == nil {
		return "", 0, errorf("give memory in whole megabytes or gigabytes, such as 512m or 8g, not %s", strconv.QuoteToASCII(text))
	}
	count, err := strconv.ParseInt(match[1], 10, 64)
	if err != nil {
		return "", 0, errorf("memory %s is out of range", strconv.QuoteToASCII(text))
	}
	unit := strings.ToLower(match[2])
	factor := mib
	if unit == "g" {
		factor = gib
	}
	if count > maxSandboxMemoryBytes/factor {
		return "", 0, errorf("memory %s exceeds the supported maximum", strconv.QuoteToASCII(text))
	}
	return match[1] + unit, count * factor, nil
}

func FormatMemory(bytes int64) string {
	if bytes%gib == 0 {
		return fmt.Sprintf("%dg", bytes/gib)
	}
	return fmt.Sprintf("%dm", bytes/mib)
}

func refuseSandbox(data map[string]any, who string) error {
	if _, present := data["sandbox"]; present {
		return errorf("%s cannot set [sandbox]; %s", who, sandboxOwnerReason)
	}
	return nil
}

func decodeSandbox(value any, where string) (SandboxSettings, error) {
	var sandbox SandboxSettings
	if value == nil {
		return sandbox, nil
	}
	table, ok := value.(map[string]any)
	if !ok {
		return sandbox, errorf("%s: [sandbox] must be a table", where)
	}
	where += " [sandbox]"
	if err := checkKeys(table, sandboxKeys, where); err != nil {
		return sandbox, err
	}
	if raw, present := table["cpus"]; present {
		number, ok := raw.(int64)
		if !ok {
			return sandbox, errorf("%s: cpus must be a whole number from 1 to %d", where, maxSandboxCPUs)
		}
		cpus := int(number)
		if int64(cpus) != number {
			return sandbox, errorf("%s: cpus must be a whole number from 1 to %d", where, maxSandboxCPUs)
		}
		if err := CheckCPUs(cpus); err != nil {
			return sandbox, errorf("%s: %v", where, err)
		}
		sandbox.CPUs = &cpus
	}
	if raw, present := table["memory"]; present {
		text, ok := raw.(string)
		if !ok {
			return sandbox, errorf(`%s: memory must be a string such as "8g" or "512m"`, where)
		}
		normalized, bytes, err := ParseMemory(text)
		if err != nil {
			return sandbox, errorf("%s: memory: %v", where, err)
		}
		sandbox.Memory = normalized
		sandbox.MemoryBytes = bytes
	}
	if raw, present := table["disk"]; present {
		text, ok := raw.(string)
		if !ok {
			return sandbox, errorf(`%s: disk must be a string such as "40g"`, where)
		}
		if err := CheckDiskSize(text); err != nil {
			return sandbox, errorf("%s: disk: %v", where, err)
		}
		sandbox.Disk = text
	}
	if raw, present := table["max_total_memory"]; present {
		text, ok := raw.(string)
		if !ok {
			return sandbox, errorf(`%s: max_total_memory must be a string such as "40g"`, where)
		}
		normalized, bytes, err := ParseMemory(text)
		if err != nil {
			return sandbox, errorf("%s: max_total_memory: %v", where, err)
		}
		sandbox.MaxTotalMemory = normalized
		sandbox.MaxTotalMemoryBytes = bytes
	}
	if sandbox.MemoryBytes > 0 && sandbox.MaxTotalMemoryBytes > 0 && sandbox.MemoryBytes > sandbox.MaxTotalMemoryBytes {
		return sandbox, errorf("%s: memory (%s) exceeds max_total_memory (%s)", where, sandbox.Memory, sandbox.MaxTotalMemory)
	}
	return sandbox, nil
}
