//go:build !windows

package sandbox

func isProtectedWritePathForRoots(abs string, stateRoots []string) bool {
	for _, root := range stateRoots {
		if root != "" && IsProtectedWritePath(abs, root) {
			return true
		}
	}
	return false
}
