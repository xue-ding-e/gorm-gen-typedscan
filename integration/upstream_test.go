//go:build postgres && !optimized

package integration

import "github.com/xue-ding-e/gorm-gen-typedscan/integration/query"

func preparedRoot(source query.IRecordDo) query.IRecordDo {
	return source
}
