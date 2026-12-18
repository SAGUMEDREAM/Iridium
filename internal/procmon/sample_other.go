//go:build !linux && !darwin && !windows

package procmon

type processReader struct{}

func (*processReader) read(int) (counters, bool) { return counters{}, false }
