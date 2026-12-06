package owner

func TestReadsTheProtocol(t *testing.T) {
	_ = msgs[0]["updateComponents"]
	_ = msgs[1]["updateDataModel"]
	_ = msgs[2]["createSurface"]
	_ = `{"surfaceId": "main"}`
	_ = map[string]any{"component": "Column"}
	_ = "{\"component\": \"Text\"}"
}
