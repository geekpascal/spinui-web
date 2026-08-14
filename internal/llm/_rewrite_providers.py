import io

path = "client.go"

new_func = '''func Providers() []Provider {
	out := []Provider{{
		ID:           "suicode",
		Name:         "SuiCode",
		BaseURL:      "",
		DefaultModel: "auto",
		Models:       []string{"auto"},
		EnvKey:       "",
		NeedsKey:     false,
		Description:  "Agentic orchestrator - picks the best configured model per task (Kimi for vision, DeepSeek for complex, fast models for quick).",
	}}
	for _, p := range providerCatalog {
		models := catalogModelsForProvider(p.ID)
		if len(models) == 0 {
			models = []string{p.DefaultModel}
		}
		hasDefault := false
		for _, m := range models {
			if m == p.DefaultModel {
				hasDefault = true
				break
			}
		}
		if !hasDefault {
			models = append([]string{p.DefaultModel}, models...)
		}
		out = append(out, Provider{
			ID:           p.ID,
			Name:         p.Name,
			BaseURL:      p.BaseURL,
			DefaultModel: p.DefaultModel,
			Models:       models,
			EnvKey:       p.EnvKey,
			NeedsKey:     p.NeedsKey,
			Description:  p.Description,
		})
	}
	return out
}'''.splitlines()

lines = io.open(path, encoding="utf-8").read().splitlines()
assert lines[146] == "func Providers() []Provider {", repr(lines[146])
assert lines[245] == "}", repr(lines[245])

new_lines = lines[:146] + new_func + lines[246:]
io.open(path, "w", encoding="utf-8", newline="\n").write("\n".join(new_lines) + "\n")
print("rewrote Providers() lines", 146 + 1, "to", 146 + len(new_func))
