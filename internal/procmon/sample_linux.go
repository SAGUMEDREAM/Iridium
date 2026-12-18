package procmon

import (
	"bytes"
	"os"
	"strconv"
	"strings"
)

type processReader struct{}

func (*processReader) read(pid int) (c counters, ok bool) {
	dir := "/proc/" + strconv.Itoa(pid)
	stat, err := os.ReadFile(dir + "/stat")
	if err != nil {
		return
	}
	// comm can itself contain spaces, parentheses and newlines.
	end := bytes.LastIndexByte(stat, ')')
	if end < 0 {
		return
	}
	fields := bytes.Fields(stat[end+1:]) // starts at field 3 (state)
	if len(fields) < 22 || fields[0][0] == 'Z' || fields[0][0] == 'X' {
		return
	}
	user, e1 := strconv.ParseUint(string(fields[11]), 10, 64)
	system, e2 := strconv.ParseUint(string(fields[12]), 10, 64)
	start, e3 := strconv.ParseUint(string(fields[19]), 10, 64)
	if e1 != nil || e2 != nil || e3 != nil {
		return
	}
	c.start = start
	c.cpuNS = (user + system) * 10_000_000 // Linux /proc exports USER_HZ (100 ticks/s).
	rss := fields[21]
	if data, err := os.ReadFile(dir + "/statm"); err == nil {
		if mem := bytes.Fields(data); len(mem) > 1 {
			rss = mem[1]
		}
	}
	pages, _ := strconv.ParseUint(string(rss), 10, 64)
	c.mem = pages * uint64(os.Getpagesize())

	if data, err := os.ReadFile(dir + "/io"); err == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			key, value, _ := strings.Cut(line, ": ")
			n, _ := strconv.ParseUint(value, 10, 64)
			switch key {
			case "rchar":
				c.read = n
			case "wchar":
				c.write = n
			case "read_bytes":
				c.physRead = n
			case "write_bytes":
				c.physWrite = n
			}
		}
		c.hasIO = true
	}

	// Each thread has its own children list, including Go's worker threads.
	tasks, _ := os.ReadDir(dir + "/task")
	for _, task := range tasks {
		data, _ := os.ReadFile(dir + "/task/" + task.Name() + "/children")
		for _, field := range bytes.Fields(data) {
			if child, err := strconv.Atoi(string(field)); err == nil {
				c.children = append(c.children, child)
			}
		}
	}
	return c, true
}
