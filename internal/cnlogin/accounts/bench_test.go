// SPDX-License-Identifier: GPL-3.0-or-later

package accounts

import (
	"fmt"
	"testing"

	"github.com/nerv-base/Oddward/internal/database/dbtest"
)

func BenchmarkImportLegacySteadyState_8Accounts(b *testing.B) {
	dir := b.TempDir()
	db := dbtest.Open(b)
	p := newFakeProtector(b)
	s, err := Open(db, dir, p)
	if err != nil {
		b.Fatal(err)
	}
	for i := 1; i <= 8; i++ {
		if _, err := s.Save(Account{Label: fmt.Sprintf("账号 %d", i)}, sampleSecret(i)); err != nil {
			b.Fatal(err)
		}
	}
	if err := s.ImportLegacy(b.Context()); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := s.ImportLegacy(b.Context()); err != nil {
			b.Fatal(err)
		}
	}
}
