package tui

import (
	"regexp"
	"strings"
)

var refusedWrite = regexp.MustCompile("(?i)拒绝了对工作树文件的写入|denied permission to (?:write|edit)|(写入|写文件|创建文件|修改文件|编辑文件|文件写)[^。!?\\n]{0,20}(被拒|权限不足|没有权限|未获授权)|(?:write|edit)(?: tool| access)? (?:permission )?(?:was )?(?:denied|refused)|permission denied (?:for|to) (?:write|edit)")
var negatedDenial = regexp.MustCompile("(?i)(未|没有|并非|不再)(被)?拒绝|未出现权限不足|not denied")
var confirmedWrite = regexp.MustCompile("(?i)已(?:成功)?(?:完成并提交|写入|修改并提交|创建并提交)|successfully (?:wrote|committed)|changes committed")

// Archive records are newest first. Treat these reports as hints only.
func recentWriteDenial(h archive, agent string) bool {
	count := 0
	for _, r := range h.Records {
		if !strings.EqualFold(r.Agent, agent) || isActiveStatus(r.State) {
			continue
		}
		count++
		if blockedWriteReport(r) {
			return true
		}
		if confirmedWrite.MatchString(r.Body) {
			return false
		}
		if count >= 5 {
			break
		}
	}
	return false
}

func blockedWriteReport(r record) bool {
	if r.Decision == "merged" || confirmedWrite.MatchString(r.Body) {
		return false
	}
	for _, line := range strings.Split(r.Body, "\n") {
		if refusedWrite.MatchString(line) && !negatedDenial.MatchString(line) {
			return true
		}
	}
	return false
}
