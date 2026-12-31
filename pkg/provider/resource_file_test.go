package provider

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/hashicorp/terraform-plugin-sdk/helper/acctest"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/resource"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	"github.com/hashicorp/terraform-plugin-sdk/v2/terraform"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "goauthentik.io/api/v3"
)

const (
	testFileSVG      = `<svg xmlns="http://www.w3.org/2000/svg" width="1" height="1"/>`
	testFileOtherSVG = `<svg xmlns="http://www.w3.org/2000/svg" width="2" height="2"/>`
)

func TestAccResourceFile(t *testing.T) {
	name := fmt.Sprintf("tf-acc/%s.svg", acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum))
	source := filepath.Join(t.TempDir(), "icon.svg")
	writeSource := func(content string) func() {
		return func() {
			require.NoError(t, os.WriteFile(source, []byte(content), 0o600))
		}
	}
	writeSource(testFileSVG)()

	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerFactories,
		CheckDestroy: func(*terraform.State) error {
			return testAccCheckFileMissing(t, name)
		},
		Steps: []resource.TestStep{
			{
				Config: testAccResourceFile(name, "source", source),
				Check: resource.ComposeTestCheckFunc(
					resource.TestCheckResourceAttr("authentik_file.file", "id", name),
					resource.TestCheckResourceAttr("authentik_file.file", "sha256", hashFile([]byte(testFileSVG))),
					resource.TestCheckResourceAttr("authentik_file.file", "mime_type", "image/svg+xml"),
					resource.TestCheckResourceAttr("authentik_application.app", "meta_icon", name),
				),
			},
			{
				ResourceName:            "authentik_file.file",
				ImportState:             true,
				ImportStateVerify:       true,
				ImportStateVerifyIgnore: []string{"source"},
			},
			{
				ResourceName:  "authentik_file.file",
				ImportState:   true,
				ImportStateId: "/" + name,
				ExpectError:   regexp.MustCompile("Invalid file name"),
			},
			// Changed local file
			{
				PreConfig: writeSource(testFileOtherSVG),
				Config:    testAccResourceFile(name, "source", source),
				Check:     testAccCheckFileContent(t, name, testFileOtherSVG),
			},
			// Content changed outside of Terraform
			{
				PreConfig: func() {
					c := testAccFileClient(t)
					_, err := c.client.AdminAPI.AdminFileDestroy(t.Context()).Name(name).Execute()
					require.NoError(t, err)
					_, err = uploadFile(t.Context(), c, name, []byte("changed"))
					require.NoError(t, err)
				},
				Config: testAccResourceFile(name, "source", source),
				Check:  testAccCheckFileContent(t, name, testFileOtherSVG),
			},
			// Deleted outside of Terraform
			{
				PreConfig: func() {
					_, err := testAccFileClient(t).client.AdminAPI.AdminFileDestroy(t.Context()).Name(name).Execute()
					require.NoError(t, err)
				},
				Config: testAccResourceFile(name, "source", source),
				Check:  testAccCheckFileContent(t, name, testFileOtherSVG),
			},
			{
				Config: testAccResourceFile(name, "content", testFileSVG),
				Check:  testAccCheckFileContent(t, name, testFileSVG),
			},
			// Binary content
			{
				Config: testAccResourceFile(name, "content_base64", base64.StdEncoding.EncodeToString([]byte{0x89, 0x00, 0xff})),
				Check:  testAccCheckFileContent(t, name, "\x89\x00\xff"),
			},
			// Renamed
			{
				Config: testAccResourceFile("renamed/"+name, "source", source),
				Check: resource.ComposeTestCheckFunc(
					testAccCheckFileContent(t, "renamed/"+name, testFileOtherSVG),
					resource.TestCheckResourceAttr("authentik_application.app", "meta_icon", "renamed/"+name),
					func(*terraform.State) error {
						return testAccCheckFileMissing(t, name)
					},
				),
			},
		},
	})
	resource.Test(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerTestFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccResourceFile(name, "source", source),
				ExpectError: regexp.MustCompile("mock-failed-request"),
			},
		},
	})
}

func TestAccResourceFile_Existing(t *testing.T) {
	name := fmt.Sprintf("tf-acc/%s.svg", acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum))
	resource.ParallelTest(t, resource.TestCase{
		PreCheck: func() {
			testAccPreCheck(t)
			c := testAccFileClient(t)
			_, err := uploadFile(t.Context(), c, name, []byte(testFileSVG))
			require.NoError(t, err)
			t.Cleanup(func() {
				// The context of the test is already cancelled here
				_, err := c.client.AdminAPI.AdminFileDestroy(context.Background()).Name(name).Execute()
				assert.NoError(t, err)
			})
		},
		ProviderFactories: providerFactories,
		Steps: []resource.TestStep{
			{
				Config:      testAccResourceFile(name, "content", testFileOtherSVG),
				ExpectError: regexp.MustCompile("already exists in authentik"),
			},
		},
	})
}

// The content is unknown when planning, as another resource generates it
func TestAccResourceFile_UnknownContent(t *testing.T) {
	name := fmt.Sprintf("tf-acc/%s.svg", acctest.RandStringFromCharSet(10, acctest.CharSetAlphaNum))
	config := func(content string) string {
		return fmt.Sprintf(`
resource "terraform_data" "content" {
  input = %[2]q
}

resource "authentik_file" "file" {
  name    = %[1]q
  content = terraform_data.content.output
}
`, name, content)
	}
	resource.ParallelTest(t, resource.TestCase{
		PreCheck:          func() { testAccPreCheck(t) },
		ProviderFactories: providerFactories,
		CheckDestroy: func(*terraform.State) error {
			return testAccCheckFileMissing(t, name)
		},
		Steps: []resource.TestStep{
			{
				Config: config(testFileSVG),
				Check:  testAccCheckFileContent(t, name, testFileSVG),
			},
			{
				Config: config(testFileOtherSVG),
				Check:  testAccCheckFileContent(t, name, testFileOtherSVG),
			},
		},
	})
}

func TestAccResourceFile_Invalid(t *testing.T) {
	for name, tc := range map[string]struct {
		config string
		err    string
	}{
		"theme placeholder": {testAccResourceFile("logo-%%(theme)s.svg", "content", "a"), "File name can't contain"},
		"absolute name":     {testAccResourceFile("/logo.svg", "content", "a"), "Invalid file name"},
		"missing source":    {testAccResourceFile("logo.svg", "source", "/does/not/exist.svg"), "failed to read source"},
		"empty":             {testAccResourceFile("logo.svg", "content", ""), "file is empty"},
		"invalid base64":    {testAccResourceFile("logo.svg", "content_base64", "%%"), "failed to decode content_base64"},
		"no content":        {`resource "authentik_file" "file" { name = "logo.svg" }`, "one of `content,content_base64,source`"},
	} {
		t.Run(name, func(t *testing.T) {
			resource.Test(t, resource.TestCase{
				PreCheck:          func() { testAccPreCheck(t) },
				ProviderFactories: providerFactories,
				Steps: []resource.TestStep{{
					Config:      tc.config,
					PlanOnly:    true,
					ExpectError: regexp.MustCompile(tc.err),
				}},
			})
		})
	}
}

func testAccFileClient(t *testing.T) *APIClient {
	return &APIClient{client: testAccClient(t)}
}

func testAccCheckFileContent(t *testing.T, name string, content string) resource.TestCheckFunc {
	return func(*terraform.State) error {
		c := testAccFileClient(t)
		file, _, err := findFile(t.Context(), c, name)
		if err != nil {
			return err
		}
		if file == nil {
			return fmt.Errorf("file %q doesn't exist", name)
		}
		actual, err := downloadFile(t.Context(), c, file)
		if err != nil {
			return err
		}
		if string(actual) != content {
			return fmt.Errorf("file %q has unexpected content %q", name, actual)
		}
		return nil
	}
}

func testAccCheckFileMissing(t *testing.T, name string) error {
	file, _, err := findFile(t.Context(), testAccFileClient(t), name)
	if err != nil {
		return err
	}
	if file != nil {
		return fmt.Errorf("file %q still exists", name)
	}
	return nil
}

func testAccResourceFile(name string, contentKey string, content string) string {
	return fmt.Sprintf(`
resource "authentik_file" "file" {
  name = %[1]q
  %[2]s = %[3]q
  lifecycle {
    create_before_destroy = true
  }
}

resource "authentik_application" "app" {
  name      = %[4]q
  slug      = %[4]q
  meta_icon = authentik_file.file.name
}
`, name, contentKey, content, "tf-acc-file-"+hashFile([]byte(filepath.Base(name)))[:10])
}

// fakeFileServer is an in-memory version of authentik's file API
type fakeFileServer struct {
	*httptest.Server
	files map[string]string
	// uploads is the amount of accepted uploads
	uploads int
	// failUploads is the amount of uploads to reject
	failUploads int
	// failListAfterUpload rejects listing files once there is one
	failListAfterUpload bool
	// failUsedBy rejects listing the objects that use a file
	failUsedBy bool
	// downloadStatus overrides the status of downloads
	downloadStatus int
	// downloadURL overrides where files are downloaded from
	downloadURL string
	downloads   []*http.Request
}

func newFakeFileServer(t *testing.T) *fakeFileServer {
	s := &fakeFileServer{files: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v3/admin/file/{$}", func(w http.ResponseWriter, r *http.Request) {
		if s.failListAfterUpload && len(s.files) > 0 {
			http.Error(w, "list rejected", http.StatusInternalServerError)
			return
		}
		files := []map[string]string{}
		for name := range s.files {
			base := s.downloadURL
			if base == "" {
				base = s.URL
			}
			files = append(files, map[string]string{"name": name, "mime_type": "image/svg+xml", "url": base + "/files/" + name + "?token=signed"})
		}
		w.Header().Set("Content-Type", "application/json")
		assert.NoError(t, json.NewEncoder(w).Encode(files))
	})
	mux.HandleFunc("POST /api/v3/admin/file/{$}", func(w http.ResponseWriter, r *http.Request) {
		if s.failUploads > 0 {
			s.failUploads--
			http.Error(w, "upload rejected", http.StatusInternalServerError)
			return
		}
		f, _, err := r.FormFile("file")
		if !assert.NoError(t, err) {
			return
		}
		content, err := io.ReadAll(f)
		assert.NoError(t, err)
		s.files[r.FormValue("name")] = string(content)
		s.uploads++
	})
	mux.HandleFunc("DELETE /api/v3/admin/file/{$}", func(w http.ResponseWriter, r *http.Request) {
		delete(s.files, r.URL.Query().Get("name"))
	})
	mux.HandleFunc("GET /api/v3/admin/file/used_by/{$}", func(w http.ResponseWriter, r *http.Request) {
		if s.failUsedBy {
			http.Error(w, "used by rejected", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, err := io.WriteString(w, `[{"app":"authentik_core","model_name":"application","pk":"1","name":"Grafana","action":"left_dangling"}]`)
		assert.NoError(t, err)
	})
	mux.HandleFunc("GET /files/{name...}", func(w http.ResponseWriter, r *http.Request) {
		s.downloads = append(s.downloads, r)
		if s.downloadStatus != 0 {
			w.Header().Set("Location", "/files/login")
			w.WriteHeader(s.downloadStatus)
			return
		}
		_, err := io.WriteString(w, s.files[r.PathValue("name")])
		assert.NoError(t, err)
	})
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

func (s *fakeFileServer) client() *APIClient {
	config := api.NewConfiguration()
	config.Servers = api.ServerConfigurations{{URL: s.URL + "/api/v3"}}
	config.HTTPClient = &http.Client{Transport: GetTLSTransport(false)}
	config.AddDefaultHeader("Authorization", "Bearer secret")
	config.AddDefaultHeader("X-Custom", "custom")
	return &APIClient{client: api.NewAPIClient(config)}
}

func testFileResourceData(t *testing.T, content string) *schema.ResourceData {
	d := schema.TestResourceDataRaw(t, resourceFile().Schema, map[string]any{"name": "a.svg", "content": content})
	d.SetId("a.svg")
	return d
}

// testFileApply plans and applies the config on top of the state
func testFileApply(t *testing.T, s *fakeFileServer, state *terraform.InstanceState, config map[string]any) (*terraform.InstanceState, diag.Diagnostics) {
	res := resourceFile()
	diff, err := res.Diff(t.Context(), state, terraform.NewResourceConfigRaw(config), s.client())
	require.NoError(t, err)
	require.NotNil(t, diff)
	return res.Apply(t.Context(), state, diff, s.client())
}

func TestResourceFile_UpdateSourceOnly(t *testing.T) {
	s := newFakeFileServer(t)
	first := filepath.Join(t.TempDir(), "first.svg")
	second := filepath.Join(t.TempDir(), "second.svg")
	require.NoError(t, os.WriteFile(first, []byte("content"), 0o600))
	require.NoError(t, os.WriteFile(second, []byte("content"), 0o600))

	state, diags := testFileApply(t, s, nil, map[string]any{"name": "a.svg", "source": first})
	require.Empty(t, diags)
	state, diags = testFileApply(t, s, state, map[string]any{"name": "a.svg", "source": second})
	require.Empty(t, diags)
	assert.Equal(t, second, state.Attributes["source"])
	assert.Equal(t, 1, s.uploads)
}

func TestResourceFile_UpdateFails(t *testing.T) {
	s := newFakeFileServer(t)
	state, diags := testFileApply(t, s, nil, map[string]any{"name": "a.svg", "content": "old"})
	require.Empty(t, diags)

	s.failUploads = 1
	state, diags = testFileApply(t, s, state, map[string]any{"name": "a.svg", "content": "new"})
	require.True(t, diags.HasError())
	assert.Equal(t, "old", s.files["a.svg"])
	// The next plan only retries the update if the state has the previous content
	assert.Equal(t, "old", state.Attributes["content"])
	assert.Equal(t, hashFile([]byte("old")), state.Attributes["sha256"])

	state, diags = testFileApply(t, s, state, map[string]any{"name": "a.svg", "content": "new"})
	require.Empty(t, diags)
	assert.Equal(t, "new", s.files["a.svg"])
	assert.Equal(t, hashFile([]byte("new")), state.Attributes["sha256"])
}

func TestResourceFile_ContentChangedAfterPlan(t *testing.T) {
	s := newFakeFileServer(t)
	source := filepath.Join(t.TempDir(), "icon.svg")
	require.NoError(t, os.WriteFile(source, []byte("planned"), 0o600))

	res := resourceFile()
	config := terraform.NewResourceConfigRaw(map[string]any{"name": "a.svg", "source": source})
	diff, err := res.Diff(t.Context(), nil, config, s.client())
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(source, []byte("changed"), 0o600))
	_, diags := res.Apply(t.Context(), nil, diff, s.client())
	require.True(t, diags.HasError())
	assert.Contains(t, diags[0].Summary, "changed after the plan was created")
	assert.Empty(t, s.files)
}

// An error after the upload would taint the resource, which can't be replaced as its own file already exists
func TestResourceFile_CreateSucceedsAfterUpload(t *testing.T) {
	newData := func() *schema.ResourceData {
		return schema.TestResourceDataRaw(t, resourceFile().Schema, map[string]any{"name": "a.svg", "content": "content"})
	}

	t.Run("unreachable storage", func(t *testing.T) {
		s := newFakeFileServer(t)
		storage := newFakeFileServer(t)
		s.downloadURL = storage.URL
		storage.Close()

		d := newData()
		assert.Empty(t, resourceFileCreate(t.Context(), d, s.client()))
		assert.Equal(t, "a.svg", d.Id())
		assert.Equal(t, hashFile([]byte("content")), d.Get("sha256"))
		assert.Equal(t, "image/svg+xml", d.Get("mime_type"))
	})

	t.Run("failed list", func(t *testing.T) {
		s := newFakeFileServer(t)
		s.failListAfterUpload = true

		d := newData()
		diags := resourceFileCreate(t.Context(), d, s.client())
		assert.False(t, diags.HasError())
		assert.Len(t, diags, 1)
		assert.Equal(t, "a.svg", d.Id())
		assert.Equal(t, hashFile([]byte("content")), d.Get("sha256"))
	})
}

func TestResourceFile_ReplaceRestores(t *testing.T) {
	s := newFakeFileServer(t)
	s.files["a.svg"] = "old"

	s.failUploads = 1
	diags := replaceFile(t.Context(), s.client(), testFileResourceData(t, "new"))
	assert.True(t, diags.HasError())
	assert.Equal(t, "old", s.files["a.svg"])

	s.failUploads = 2
	diags = replaceFile(t.Context(), s.client(), testFileResourceData(t, "new"))
	assert.True(t, diags.HasError())
	assert.Contains(t, diags[len(diags)-1].Summary, "the file may be missing")

	s.files["a.svg"] = "old"
	diags = replaceFile(t.Context(), s.client(), testFileResourceData(t, "new"))
	assert.False(t, diags.HasError())
	assert.Equal(t, "new", s.files["a.svg"])
}

func TestResourceFile_DownloadHeaders(t *testing.T) {
	s := newFakeFileServer(t)
	s.files["a.svg"] = "content"
	storage := newFakeFileServer(t)
	storage.files["a.svg"] = "content"

	assert.False(t, resourceFileRead(t.Context(), testFileResourceData(t, "content"), s.client()).HasError())
	require.Len(t, s.downloads, 1)
	assert.Empty(t, s.downloads[0].Header.Get("Authorization"))
	assert.Equal(t, "custom", s.downloads[0].Header.Get("X-Custom"))

	s.downloadURL = storage.URL
	assert.False(t, resourceFileRead(t.Context(), testFileResourceData(t, "content"), s.client()).HasError())
	require.Len(t, storage.downloads, 1)
	assert.Empty(t, storage.downloads[0].Header.Get("Authorization"))
	assert.Empty(t, storage.downloads[0].Header.Get("X-Custom"))
}

func TestResourceFile_DownloadFails(t *testing.T) {
	s := newFakeFileServer(t)
	s.files["a.svg"] = "content"
	storage := newFakeFileServer(t)
	s.downloadURL = storage.URL
	storage.Close()

	d := testFileResourceData(t, "content")
	diags := resourceFileRead(t.Context(), d, s.client())
	require.True(t, diags.HasError())
	assert.Contains(t, diags[0].Summary, `failed to download file "a.svg"`)
	assert.NotContains(t, diags[0].Summary, "signed")
	assert.Equal(t, "a.svg", d.Id())
}

func TestResourceFile_DownloadStatus(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			s := newFakeFileServer(t)
			s.files["a.svg"] = "content"
			s.downloadStatus = status

			diags := resourceFileRead(t.Context(), testFileResourceData(t, "content"), s.client())
			require.True(t, diags.HasError())
			assert.Contains(t, diags[0].Summary, http.StatusText(status))
			// A redirect isn't followed
			assert.Len(t, s.downloads, 1)
		})
	}
}

func TestResourceFile_DeleteWithoutUsedBy(t *testing.T) {
	s := newFakeFileServer(t)
	s.files["a.svg"] = "content"
	s.failUsedBy = true

	diags := resourceFileDelete(t.Context(), testFileResourceData(t, "content"), s.client())
	assert.False(t, diags.HasError())
	require.Len(t, diags, 1)
	assert.Contains(t, diags[0].Summary, "Failed to check")
	assert.Empty(t, s.files)
}

func TestResourceFile_DeleteWarnsWhenUsed(t *testing.T) {
	s := newFakeFileServer(t)
	s.files["a.svg"] = "content"

	diags := resourceFileDelete(t.Context(), testFileResourceData(t, "content"), s.client())
	assert.False(t, diags.HasError())
	require.Len(t, diags, 1)
	assert.Contains(t, diags[0].Detail, "Grafana")
	assert.Empty(t, s.files)
}
