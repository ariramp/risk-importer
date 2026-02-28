package parser

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
)

func ParseCSV(data []byte) (Table, error) {
	r := csv.NewReader(bytes.NewReader(data))
	r.TrimLeadingSpace = true

	var all [][]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return Table{}, fmt.Errorf("csv read: %w", err)
		}
		all = append(all, rec)
	}

	if len(all) == 0 {
		return Table{}, fmt.Errorf("empty csv")
	}

	header := all[0]
	rows := all[1:]
	return Table{Header: header, Rows: rows}, nil
}
