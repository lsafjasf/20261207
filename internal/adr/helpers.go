package adr

import "encoding/json"

func clone(d *Decision) *Decision {
	b, err := json.Marshal(d)
	if err != nil {
		panic(err)
	}
	var out Decision
	if err := json.Unmarshal(b, &out); err != nil {
		panic(err)
	}
	return &out
}

func sortByID(list []*Decision) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j-1].ID > list[j].ID; j-- {
			list[j-1], list[j] = list[j], list[j-1]
		}
	}
}
