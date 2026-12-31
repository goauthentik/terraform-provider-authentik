package provider

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/hashicorp/go-cty/cty"
	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
	api "goauthentik.io/api/v3"
	"goauthentik.io/terraform-provider-authentik/pkg/helpers"
)

// fileThemeVariable is replaced by authentik with the active theme when it resolves a file name
const fileThemeVariable = "%(theme)s"

const fileRestoreTimeout = time.Minute

var fileContentKeys = []string{"source", "content", "content_base64"}

func resourceFile() *schema.Resource {
	return &schema.Resource{
		Description: "Customization --- Manage a file in authentik's media storage, for example an application icon or a brand logo. " +
			"Use the `name` attribute to reference the file from other resources.\n\n" +
			"The file is downloaded on every refresh to detect changes made outside of Terraform, " +
			"so the machine running Terraform must be able to reach the storage backend. " +
			"The authentik API can't overwrite files, so a file is briefly missing while its content is updated.",
		CreateContext: resourceFileCreate,
		ReadContext:   resourceFileRead,
		UpdateContext: resourceFileUpdate,
		DeleteContext: resourceFileDelete,
		CustomizeDiff: resourceFileCustomizeDiff,
		Importer: &schema.ResourceImporter{
			StateContext: resourceFileImport,
		},
		Schema: map[string]*schema.Schema{
			"name": {
				Type:             schema.TypeString,
				Required:         true,
				ForceNew:         true,
				Description:      "Name of the file in authentik, including its folder, for example `application-icons/example.svg`.",
				ValidateDiagFunc: validateFileName,
			},
			"source": {
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: fileContentKeys,
				Description:  "Path to a local file to upload. The file must exist when planning, which includes `terraform destroy` unless it runs with `-refresh=false`.",
			},
			"content": {
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: fileContentKeys,
				Description:  "Content of the file as UTF-8 text.",
			},
			"content_base64": {
				Type:         schema.TypeString,
				Optional:     true,
				ExactlyOneOf: fileContentKeys,
				Description:  "Content of the file, base64-encoded. Use this for generated binary data.",
			},
			"sha256": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "Hex-encoded SHA-256 hash of the file's content.",
			},
			"mime_type": {
				Type:        schema.TypeString,
				Computed:    true,
				Description: "MIME type that authentik derives from the file's name.",
			},
		},
	}
}

func validateFileName(i any, p cty.Path) diag.Diagnostics {
	name := i.(string)
	if strings.Contains(name, fileThemeVariable) {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       fmt.Sprintf("File name can't contain %s", fileThemeVariable),
			Detail:        "Create one file per theme, for example logo-light.svg and logo-dark.svg, and use the placeholder only where the file is referenced.",
			AttributePath: p,
		}}
	}
	// authentik lists files by their normalized name, so any other name would never be found again
	if name == "" || name == "." || path.IsAbs(name) || strings.HasPrefix(name, "../") || path.Clean(name) != name {
		return diag.Diagnostics{{
			Severity:      diag.Error,
			Summary:       "Invalid file name",
			Detail:        fmt.Sprintf("%q must be a normalized relative path, for example application-icons/example.svg.", name),
			AttributePath: p,
		}}
	}
	return nil
}

func hashFile(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// fileContent returns the configured content of the file
func fileContent(d interface{ GetOk(string) (any, bool) }) ([]byte, error) {
	var content []byte
	var err error
	if source, ok := d.GetOk("source"); ok {
		content, err = os.ReadFile(source.(string))
		if err != nil {
			return nil, fmt.Errorf("failed to read source: %w", err)
		}
	} else if encoded, ok := d.GetOk("content_base64"); ok {
		content, err = base64.StdEncoding.DecodeString(encoded.(string))
		if err != nil {
			return nil, fmt.Errorf("failed to decode content_base64: %w", err)
		}
	} else if text, ok := d.GetOk("content"); ok {
		content = []byte(text.(string))
	}
	if len(content) == 0 {
		return nil, errors.New("file is empty, authentik doesn't accept empty files")
	}
	return content, nil
}

// plannedFileContent returns the configured content, and fails if it's not the content that was planned
func plannedFileContent(d *schema.ResourceData) ([]byte, error) {
	content, err := fileContent(d)
	if err != nil {
		return nil, err
	}
	if planned := d.Get("sha256").(string); planned != "" && planned != hashFile(content) {
		return nil, errors.New("content of the file changed after the plan was created, create a new plan")
	}
	return content, nil
}

func resourceFileCustomizeDiff(ctx context.Context, d *schema.ResourceDiff, m any) error {
	for _, key := range fileContentKeys {
		if !d.NewValueKnown(key) {
			return d.SetNewComputed("sha256")
		}
	}
	content, err := fileContent(d)
	if err != nil {
		return err
	}
	if hash := hashFile(content); hash != d.Get("sha256").(string) {
		return d.SetNew("sha256", hash)
	}
	return nil
}

func resourceFileImport(ctx context.Context, d *schema.ResourceData, m any) ([]*schema.ResourceData, error) {
	if diags := validateFileName(d.Id(), nil); diags.HasError() {
		return nil, fmt.Errorf("%s: %s", diags[0].Summary, diags[0].Detail)
	}
	return []*schema.ResourceData{d}, nil
}

// findFile returns the uploaded file with the exact name, or nil if there is none
func findFile(ctx context.Context, c *APIClient, name string) (*api.FileList, *http.Response, error) {
	files, hr, err := c.client.AdminAPI.AdminFileList(ctx).
		Usage(api.USAGEENUM_MEDIA).
		ManageableOnly(true).
		Search(name).
		Execute()
	if err != nil {
		return nil, hr, err
	}
	for i := range files {
		if files[i].Name == name {
			return &files[i], hr, nil
		}
	}
	return nil, hr, nil
}

func uploadFile(ctx context.Context, c *APIClient, name string, content []byte) (*http.Response, error) {
	// The API client only accepts files on disk
	tmp, err := os.CreateTemp("", "authentik-file-*")
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
	}()
	if _, err := tmp.Write(content); err != nil {
		return nil, err
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return c.client.AdminAPI.AdminFileCreate(ctx).
		File(tmp).
		Name(name).
		Usage(string(api.USAGEENUM_MEDIA)).
		Execute()
}

// downloadFile returns the content behind the signed URL of a file
func downloadFile(ctx context.Context, c *APIClient, file *api.FileList) ([]byte, error) {
	config := c.client.GetConfig()

	fileURL, err := url.Parse(file.Url)
	if err != nil {
		return nil, fmt.Errorf("failed to download file %q: invalid URL", file.Name)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fileURL.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to download file %q: invalid URL", file.Name)
	}
	// The URL can point to a storage backend on another host, which must not receive credentials
	if apiURL, err := url.Parse(config.Servers[0].URL); err == nil && apiURL.Scheme == fileURL.Scheme && strings.EqualFold(apiURL.Host, fileURL.Host) {
		for key, value := range config.DefaultHeader {
			if !strings.EqualFold(key, "Authorization") {
				req.Header.Set(key, value)
			}
		}
	}

	transport := config.HTTPClient.Transport
	if tracing, ok := transport.(*tracingTransport); ok {
		// Don't report signed URLs
		transport = tracing.inner
	}
	client := &http.Client{
		Transport: transport,
		// A redirect, for example to a login page, would return the wrong content
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	res, err := client.Do(req)
	if err != nil {
		// Unwrap the error as it contains the signed URL
		if urlErr, ok := errors.AsType[*url.Error](err); ok {
			err = urlErr.Err
		}
		return nil, fmt.Errorf("failed to download file %q from %s: %w", file.Name, fileURL.Host, err)
	}
	defer func() {
		_ = res.Body.Close()
	}()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to download file %q from %s: %s", file.Name, fileURL.Host, res.Status)
	}
	content, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to download file %q from %s: %w", file.Name, fileURL.Host, err)
	}
	return content, nil
}

func resourceFileCreate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)
	name := d.Get("name").(string)

	content, err := plannedFileContent(d)
	if err != nil {
		return diag.FromErr(err)
	}

	existing, hr, err := findFile(ctx, c, name)
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	if existing != nil {
		return diag.Diagnostics{{
			Severity: diag.Error,
			Summary:  fmt.Sprintf("File %q already exists in authentik", name),
			Detail: fmt.Sprintf("To manage the existing file with Terraform, import it with the ID %q. "+
				"If this resource already manages the file, it can't be replaced under the same name with create_before_destroy: "+
				"run \"terraform untaint\" if it is tainted, and don't use the -replace option.", name),
		}}
	}

	hr, err = uploadFile(ctx, c, name, content)
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}

	d.SetId(name)
	helpers.SetWrapper(d, "sha256", hashFile(content))

	// An error would taint the resource, and its replacement would then find the uploaded file
	file, _, err := findFile(ctx, c, name)
	if err != nil {
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  fmt.Sprintf("Failed to read file %q after its upload", name),
			Detail:   err.Error(),
		}}
	}
	if file != nil {
		helpers.SetWrapper(d, "mime_type", file.MimeType)
	}
	return nil
}

func resourceFileRead(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	file, hr, err := findFile(ctx, c, d.Id())
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	if file == nil {
		d.SetId("")
		return nil
	}

	content, err := downloadFile(ctx, c, file)
	if err != nil {
		return diag.FromErr(err)
	}

	helpers.SetWrapper(d, "name", file.Name)
	helpers.SetWrapper(d, "mime_type", file.MimeType)
	helpers.SetWrapper(d, "sha256", hashFile(content))
	return nil
}

func resourceFileUpdate(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	// The same content can come from another path or attribute
	if !d.HasChange("sha256") {
		return resourceFileRead(ctx, d, m)
	}

	diags := replaceFile(ctx, c, d)
	if diags.HasError() {
		// Keep the previous hash in the state, so the next plan retries the update
		d.Partial(true)
		return diags
	}
	return resourceFileRead(ctx, d, m)
}

// replaceFile deletes and uploads the file, as the API can't overwrite files
func replaceFile(ctx context.Context, c *APIClient, d *schema.ResourceData) diag.Diagnostics {
	name := d.Id()

	content, err := plannedFileContent(d)
	if err != nil {
		return diag.FromErr(err)
	}

	var previous []byte
	existing, hr, err := findFile(ctx, c, name)
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	if existing != nil {
		previous, err = downloadFile(ctx, c, existing)
		if err != nil {
			return diag.FromErr(err)
		}
		hr, err = c.client.AdminAPI.AdminFileDestroy(ctx).Name(name).Usage(api.USAGEENUM_MEDIA).Execute()
		if err != nil {
			return helpers.HTTPToDiag(d, hr, err)
		}
	}

	hr, err = uploadFile(ctx, c, name, content)
	if err == nil {
		return nil
	}
	diags := helpers.HTTPToDiag(d, hr, err)
	if len(previous) == 0 {
		return diags
	}

	// Restore even if the update was cancelled
	restoreCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fileRestoreTimeout)
	defer cancel()
	if _, err := uploadFile(restoreCtx, c, name, previous); err != nil {
		return append(diags, diag.Errorf("failed to restore the previous content of file %q, the file may be missing: %s", name, err)...)
	}
	return append(diags, diag.Diagnostic{
		Severity: diag.Warning,
		Summary:  fmt.Sprintf("Restored the previous content of file %q", name),
	})
}

func resourceFileDelete(ctx context.Context, d *schema.ResourceData, m any) diag.Diagnostics {
	c := m.(*APIClient)

	diags := fileUsedByWarning(ctx, c, d.Id())
	hr, err := c.client.AdminAPI.AdminFileDestroy(ctx).Name(d.Id()).Usage(api.USAGEENUM_MEDIA).Execute()
	if err != nil {
		return helpers.HTTPToDiag(d, hr, err)
	}
	return diags
}

// fileUsedByWarning warns about objects that reference the file, as authentik deletes it regardless
func fileUsedByWarning(ctx context.Context, c *APIClient, name string) diag.Diagnostics {
	usedBy, _, err := c.client.AdminAPI.AdminFileUsedByList(ctx).Name(name).Execute()
	if err != nil {
		return diag.Diagnostics{{
			Severity: diag.Warning,
			Summary:  fmt.Sprintf("Failed to check if deleted file %q was in use", name),
			Detail:   err.Error(),
		}}
	}
	if len(usedBy) == 0 {
		return nil
	}
	detail := &bytes.Buffer{}
	detail.WriteString("These objects referenced the file when it was deleted. Ignore this if they are updated or deleted in the same apply:\n")
	for _, obj := range usedBy {
		fmt.Fprintf(detail, "  - %s.%s %q (%s)\n", obj.App, obj.ModelName, obj.Name, obj.Pk)
	}
	return diag.Diagnostics{{
		Severity: diag.Warning,
		Summary:  fmt.Sprintf("Deleted file %q was in use", name),
		Detail:   detail.String(),
	}}
}
