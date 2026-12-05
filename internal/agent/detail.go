package agent

import "github.com/yuriy-kovalchuk/ykode/internal/tools"

// detailOf asks a tool what its last result says beyond the text.
func detailOf(tool tools.Tool) tools.Detail {
	if tool.Class() == tools.ClassReads {
		return tools.Detail{} // calls that overlap have no last result of their own to report
	}
	if d, ok := tool.(tools.Detailed); ok {
		return d.LastDetail()
	}
	return tools.Detail{}
}
