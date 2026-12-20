package aidros

var liveStateReadTools = map[string]bool{
	"mem_read":      true,
	"mem_search":    true,
	"mem_grep":      true,
	"recall":        true,
	"recall_search": true,
	"task_list":     true,
	"tracker":       true,
	"inspect":       true,
	"peer":          true,
	"aidros_read":   true,
	"aidros_search": true,
}

func isLiveStateRead(name string) bool {
	return liveStateReadTools[name]
}
