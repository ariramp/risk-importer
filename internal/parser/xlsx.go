package parser

import (
	"bytes"
	"fmt"

	"github.com/xuri/excelize/v2"
)

func ParseXLSX(data []byte) (Table, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return Table{}, fmt.Errorf("open xlsx: %w", err)
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return Table{}, fmt.Errorf("xlsx has no sheets")
	}

	// per task: first sheet is enough
	sheet := sheets[0]

	rows, err := f.GetRows(sheet)
	if err != nil {
		return Table{}, fmt.Errorf("get rows: %w", err)
	}
	if len(rows) == 0 {
		return Table{}, fmt.Errorf("empty xlsx")
	}

	header := rows[0]
	dataRows := rows[1:]
	return Table{Header: header, Rows: dataRows}, nil
}
