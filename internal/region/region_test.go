package region

import "testing"

func TestLoadMockAndLookup(t *testing.T) {
	mock, err := LoadMock("../../mock/regions.json")
	if err != nil {
		t.Fatalf("load mock: %v", err)
	}
	expression, ok := mock.Lookup("zh-CN")
	if !ok {
		t.Fatal("zh-CN region missing from mock")
	}
	if expression.Greeting != "您好" || expression.DateFormat != "2006年01月02日" {
		t.Fatalf("unexpected regional expression: %+v", expression)
	}
	if _, ok := mock.Lookup("does-not-exist"); ok {
		t.Fatal("unknown region must report missing")
	}
	if len(mock.Regions()) != 5 {
		t.Fatalf("expected five regions, got %v", mock.Regions())
	}
}
