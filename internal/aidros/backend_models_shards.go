package aidros

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var shardRe = regexp.MustCompile(`(?i)-(\d{2,5})-of-(\d{2,5})\.gguf$`)

func shardInfo(name string) (idx, total int, ok bool) {
	m := shardRe.FindStringSubmatch(baseName(name))
	if m == nil {
		return 0, 0, false
	}
	idx, _ = strconv.Atoi(m[1])
	total, _ = strconv.Atoi(m[2])
	if idx < 1 || total < 1 || idx > total {
		return 0, 0, false
	}
	return idx, total, true
}

func shardNameAt(name string, i int) string {
	m := shardRe.FindStringSubmatchIndex(name)
	if m == nil {
		return name
	}
	width := m[3] - m[2]
	totalPart := name[m[4]:m[5]]
	return name[:m[2]] + fmt.Sprintf("%0*d", width, i) + "-of-" + totalPart + name[m[5]:]
}

func isFollowerShard(name string) bool {
	idx, _, ok := shardInfo(name)
	return ok && idx > 1
}

func shardFamily(name string) []string {
	base := baseName(name)
	_, total, ok := shardInfo(base)
	if !ok {
		return []string{base}
	}
	out := make([]string, 0, total)
	for i := 1; i <= total; i++ {
		out = append(out, shardNameAt(base, i))
	}
	return out
}

func shardFamilySize(dir, name string) int64 {
	var sum int64
	for _, n := range shardFamily(name) {
		if st, err := os.Stat(filepath.Join(dir, n)); err == nil && !st.IsDir() {
			sum += st.Size()
		}
	}
	return sum
}

func shardFamilyMissing(dir, name string) []string {
	var missing []string
	for _, n := range shardFamily(name) {
		if st, err := os.Stat(filepath.Join(dir, n)); err != nil || st.IsDir() {
			missing = append(missing, n)
		}
	}
	return missing
}

func shardURLSet(dlURL, name string) (urls, names []string) {
	fam := shardFamily(name)
	if len(fam) == 1 {
		return []string{dlURL}, fam
	}
	base := baseName(name)
	for _, n := range fam {
		i := strings.LastIndex(dlURL, base)
		if i < 0 {
			return []string{dlURL}, []string{base}
		}
		urls = append(urls, dlURL[:i]+n+dlURL[i+len(base):])
		names = append(names, n)
	}
	return urls, names
}
