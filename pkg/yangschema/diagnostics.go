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
	"errors"
	"fmt"

	"github.com/go-logr/logr"
	"github.com/sdcio/yang-go/yang"
)

// checkDiagnostics returns the findings that prevent a schema as one error.
//
// TODO(ticket 09): log the warnings as a count for each code.
func checkDiagnostics(log logr.Logger, fsys *modelFS, diags []yang.Diagnostic) error {
	var errs []error
	warnings := 0
	for _, d := range diags {
		switch d.Severity {
		case yang.SeverityError:
			errs = append(errs, fmt.Errorf("%s:%d: %s (%s)",
				fsys.userPath(d.Location.File), d.Location.Line, d.Message, d.Code))
		case yang.SeverityWarning:
			warnings++
		}
	}
	if warnings > 0 {
		log.Info("the YANG compiler has warnings", "count", warnings)
	}
	if len(errs) > 0 {
		return fmt.Errorf("compiling YANG failed with %d error(s):\n%w", len(errs), errors.Join(errs...))
	}
	return nil
}
