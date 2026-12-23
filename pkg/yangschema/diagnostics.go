// Copyright 2024 Nokia
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package yangschema

import (
	"fmt"
	"strings"

	"github.com/go-logr/logr"
	"github.com/sdcio/logger"
	"github.com/sdcio/yang-go/yang"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const (
	// maxErrorSize limits the text of a modelError as it is sent. gRPC puts it
	// into a header field, and some clients drop a response with more than 8 KB
	// of them. The rest is for the other fields and for what callers add.
	maxErrorSize = 6 * 1024
	// maxMessageLen limits one finding, in characters.
	maxMessageLen = 500
)

// modelError says that a schema does not compile because of its models.
type modelError string

func (e modelError) Error() string { return string(e) }

// GRPCStatus makes gRPC answer with a code that tells clients that the same
// request will fail again.
func (e modelError) GRPCStatus() *status.Status {
	return status.New(codes.InvalidArgument, string(e))
}

// checkDiagnostics logs the findings and returns those that prevent a schema as
// one error, in the order of the compiler, which is always the same.
func checkDiagnostics(log logr.Logger, fsys *modelFS, diags []yang.Diagnostic) error {
	var errs []yang.Diagnostic
	warnings := 0
	byCode := map[string]int{}
	for _, d := range diags {
		if d.Severity == yang.SeverityError {
			errs = append(errs, d)
			continue
		}
		if d.Severity == yang.SeverityWarning {
			warnings++
			byCode[d.Code.String()]++
		}
		if log := log.V(logger.VDebug); log.Enabled() {
			log.Info("finding of the YANG compiler", "finding", describe(fsys, d), "warning", d.Severity == yang.SeverityWarning)
		}
	}
	if warnings > 0 {
		log.Info("the YANG compiler has warnings", "count", warnings, "by-code", byCode)
	}
	if len(errs) == 0 {
		return nil
	}
	err, shown := newModelError(fsys, errs)
	for _, d := range errs[shown:] {
		log.Error(nil, "error in the YANG models", "finding", describe(fsys, d))
	}
	return err
}

// newModelError also returns how many of the findings are in the error.
func newModelError(fsys *modelFS, errs []yang.Diagnostic) (modelError, int) {
	var lines strings.Builder
	shown, size := 0, 0
	for _, d := range errs {
		line := "\n" + describe(fsys, d)
		// the two lines around the findings need less than 200 bytes
		if size += sentSize(line); size > maxErrorSize-200 {
			break
		}
		lines.WriteString(line)
		shown++
	}
	text := fmt.Sprintf("the YANG models have %d errors:", len(errs))
	if len(errs) == 1 {
		text = "the YANG models have 1 error:"
	}
	text += lines.String()
	if hidden := len(errs) - shown; hidden > 0 {
		text += fmt.Sprintf("\n%d more in the log of the schema-server", hidden)
	}
	return modelError(text), shown
}

func describe(fsys *modelFS, d yang.Diagnostic) string {
	message := d.Message
	if runes := []rune(message); len(runes) > maxMessageLen {
		message = string(runes[:maxMessageLen]) + "..."
	}
	message = fmt.Sprintf("%s (%s)", message, d.Code)
	switch {
	case d.Location.File == "":
		return message
	case d.Location.Line == 0:
		return fmt.Sprintf("%s: %s", fsys.userPath(d.Location.File), message)
	}
	return fmt.Sprintf("%s:%d: %s", fsys.userPath(d.Location.File), d.Location.Line, message)
}

// sentSize returns the length of s in a gRPC status, where a percent sign and
// everything but printable ASCII is sent as %XX.
func sentSize(s string) int {
	n := len(s)
	for i := range len(s) {
		if s[i] < ' ' || s[i] > '~' || s[i] == '%' {
			n += 2
		}
	}
	return n
}
