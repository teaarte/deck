{{with .Notes}}deck: since your last turn:
{{.}}

{{end}}{{if .MemoryChanged}}deck: the memory changed since this session last got it; here it is now.
{{.Memory}}
{{end}}{{if .Retold}}deck: much happened in this topic since your last turn.
{{.Retold}}
{{else if .Missed}}deck: these messages of the topic came after your last turn; another provider may have answered them.
{{.Missed}}

{{end}}{{if gt (len .Pending) 1}}The owner's {{len .Pending}} new messages in chat topic {{.Topic}}, oldest first:
{{else}}The owner's new message in chat topic {{.Topic}}:
{{end}}{{range .Pending}}{{if .Where}}(written on {{.Where}})
{{end}}{{with .Quote}}{{.}}
{{end}}{{.Text}}
{{with .Ask}}{{.}}
{{end}}
{{end}}{{if .Explains}}Explain the request above to the owner in short: what a yes changes, why the module asks, which rights it touches and what the owner risks; then answer their questions. Only the owner answers it, by a button of its card in this topic, never by your reply.
{{end}}{{if .Summarized}}The summary of this topic is document {{.Summary}} of project master, at revision {{.Revision}}, with {{.After}} messages after it; change it with old and new and if_revision {{.Revision}}; read it with document_get only for lines you do not have.{{else}}This topic has no summary yet; deck asks for one when it grows, as document {{.Summary}} of project master.{{end}}{{if .Grown}} The topic has {{.Grown}} messages after its summary: update it by the topic-summary skill.{{end}}
{{with .Projects}}{{.}}
{{end}}{{with .Open}}{{.}}
{{end}}{{with .Recent}}The other topics the owner wrote in during the last 2 days, newest first; read a summary of project master with document_get only when the owner's message needs it:
{{.}}
{{end}}
{{if .Language}}deck gives this topic the language {{.Language}}. Is the owner's latest message above written in {{.Language}}? If not, your first call is `deck.chat_topic_lang_set` with the code of its language (such as ru or en), and you reply in it: the works, requests and words of this topic follow that mark, not your reply.{{else}}deck knows no language of this topic yet: your first call is `deck.chat_topic_lang_set` with the code of the language of the owner's latest message above (such as ru or en), and you reply in it.{{end}}
