// Copyright (c) 2017-2026 Gigamon, Inc. All rights reserved.
//
// Author: Gigamon Terraform Team (gigamon-terraform-team@gigamon.com)
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, version 3 of the License.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>

package commondatasources

import "testing"

func TestNormalizeID(t *testing.T) {
	raw, err := normalizeID("awsCredential::aws::cred-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw != "cred-1" {
		t.Fatalf("expected cred-1, got %q", raw)
	}

	raw, err = normalizeID("cred-2")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if raw != "cred-2" {
		t.Fatalf("expected cred-2, got %q", raw)
	}
}
