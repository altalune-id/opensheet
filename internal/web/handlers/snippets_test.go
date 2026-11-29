package handlers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const snippetURL = "https://sheets.example.com/api/v1/orgs/acme/projects/default/sheets/people"

func snippetCode(t *testing.T, in snippetInput) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, s := range snippetsFor(in) {
		out[s.Lang] = s.Code
	}
	require.Len(t, out, 3, "curl, JavaScript and Python")
	return out
}

func TestSnippets_CurlJSPythonForPublishedSheet(t *testing.T) {
	t.Parallel()
	got := snippetCode(t, snippetInput{URL: snippetURL, Method: "GET"})

	assert.Equal(t, `curl -sS 'https://sheets.example.com/api/v1/orgs/acme/projects/default/sheets/people' \
  -H "Authorization: Bearer $OPENSHEET_API_KEY"`, got["curl"])
	assert.Equal(t, `const res = await fetch("https://sheets.example.com/api/v1/orgs/acme/projects/default/sheets/people", {
  method: "GET",
  headers: {
    Authorization: `+"`Bearer ${process.env.OPENSHEET_API_KEY}`"+`,
  },
});
console.log(res.status, await res.json());`, got["js"])
	assert.Equal(t, `import os

import requests

res = requests.request(
    "GET",
    "https://sheets.example.com/api/v1/orgs/acme/projects/default/sheets/people",
    headers={"Authorization": f"Bearer {os.environ['OPENSHEET_API_KEY']}"},
    timeout=10,
)
print(res.status_code, res.json())`, got["python"])
}

func TestSnippets_PublicReadIsKeyless(t *testing.T) {
	t.Parallel()
	got := snippetCode(t, snippetInput{URL: snippetURL, Method: "GET", Public: true})

	assert.Equal(t, `curl -sS 'https://sheets.example.com/api/v1/orgs/acme/projects/default/sheets/people'`, got["curl"])
	for lang, code := range got {
		assert.NotContains(t, code, "Authorization", lang)
		assert.NotContains(t, code, "OPENSHEET_API_KEY", lang)
	}
}

func TestSnippets_PublicWriteStillNeedsAKey(t *testing.T) {
	t.Parallel()
	got := snippetCode(t, snippetInput{URL: snippetURL + "/rows", Method: "POST", Body: `{"column":"value"}`, Public: true})

	assert.Equal(t, `curl -sS -X POST 'https://sheets.example.com/api/v1/orgs/acme/projects/default/sheets/people/rows' \
  -H "Authorization: Bearer $OPENSHEET_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"column":"value"}'`, got["curl"])
	assert.Contains(t, got["js"], `method: "POST"`)
	assert.Contains(t, got["js"], `body: "{\"column\":\"value\"}"`)
	assert.Contains(t, got["python"], `data="{\"column\":\"value\"}"`)
	assert.Contains(t, got["python"], `"Content-Type": "application/json"`)
}

func TestSnippets_KeyIsFilledAndQuoted(t *testing.T) {
	t.Parallel()
	got := snippetCode(t, snippetInput{URL: snippetURL, Method: "GET", Key: "osk_a'b"})

	assert.Contains(t, got["curl"], `-H 'Authorization: Bearer osk_a'\''b'`)
	assert.Contains(t, got["js"], `Authorization: "Bearer osk_a'b"`)
	assert.Contains(t, got["python"], `headers={"Authorization": "Bearer osk_a'b"}`)
	assert.NotContains(t, got["python"], "import os", "a filled key reads no environment")
	for lang, code := range got {
		assert.NotContains(t, code, "OPENSHEET_API_KEY", lang)
	}
}

func TestSnippets_URLIsShellQuoted(t *testing.T) {
	t.Parallel()
	got := snippetCode(t, snippetInput{URL: "https://x.example/a'b?where=id:eq:1&limit=1", Method: "GET", Public: true})
	assert.Equal(t, `curl -sS 'https://x.example/a'\''b?where=id:eq:1&limit=1'`, got["curl"])
}

func TestSnippets_RowIDStaysExpandable(t *testing.T) {
	t.Parallel()
	got := curlFor(snippetInput{URL: snippetURL + "/rows/$ROW_ID", Method: "GET"})
	assert.Equal(t, `curl -sS 'https://sheets.example.com/api/v1/orgs/acme/projects/default/sheets/people/rows/'"$ROW_ID" \
  -H "Authorization: Bearer $OPENSHEET_API_KEY"`, got, "the row id placeholder sits outside single quotes so the shell expands it")
}

func TestEndpointCurl_BatchBodyIsAList(t *testing.T) {
	t.Parallel()
	got := endpointCurl(false)("POST", snippetURL+"/rows/batch")
	assert.Contains(t, got, `-d '[{"column":"value"}]'`)
	assert.Contains(t, endpointCurl(false)("POST", snippetURL+"/rows"), `-d '{"column":"value"}'`)
}

func TestCurlFor_IsTheSnippetSetsCurl(t *testing.T) {
	t.Parallel()
	in := snippetInput{URL: snippetURL, Method: "POST", Body: snippetWriteBody, Key: "osk_x"}
	assert.Equal(t, snippetsFor(in)[0].Code, curlFor(in))
}
