package sandbox

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var safeWorkRelPathRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*(/[a-zA-Z0-9][a-zA-Z0-9_.-]*)*$`)

// CheckWorkRelPath 校验可安全用于沙箱 /work 下相对路径（与 RunProgram 的 Files、Collect 规则一致）。
func CheckWorkRelPath(rel string) error {
	if rel == "" {
		return fmt.Errorf("sandbox: empty path")
	}
	if strings.HasPrefix(rel, ".") || strings.Contains(rel, "..") || filepath.IsAbs(rel) {
		return fmt.Errorf("sandbox: invalid path")
	}
	if !safeWorkRelPathRE.MatchString(rel) {
		return fmt.Errorf("sandbox: invalid path")
	}
	return nil
}
