package shell

import (
	"reflect"
	"testing"
)

func TestOutputLines(t *testing.T) {
	t.Parallel()
	// What vim sends around its screen with TERM=xterm-256color.
	editor := "\x1b[?1049h\x1b[22;0;0t\x1b[1;24r\x1b[?12h\x1b[?12l\x1b[27m\x1b[H\x1b[2J" +
		"apiVersion: v1\r\nkind: ConfigMap\r\n~\r\n\x1b[24;1H:wq\r" +
		"\x1b[?1l\x1b>\x1b[?1049l\x1b[23;0;0t"
	for _, tc := range []struct {
		name, transcript string
		want             []string
	}{
		{
			name:       "edited",
			transcript: editor + "configmap/demo edited\r\n",
			want:       []string{"configmap/demo edited"},
		},
		{
			name:       "cancelled",
			transcript: editor + "Edit cancelled, no changes made.\r\n",
			want:       []string{"Edit cancelled, no changes made."},
		},
		{
			// kubectl reopens the editor after an invalid edit; the reason
			// is in the file, and only the lines after the last editor count.
			name: "invalid, then closed without a change",
			transcript: editor + "error: configmaps \"demo\" is invalid\r\n" + editor +
				"A copy of your changes has been stored to \"/tmp/kubectl-edit-42.yaml\"\r\n" +
				"error: Edit cancelled, no valid changes were saved.\r\n",
			want: []string{
				`A copy of your changes has been stored to "/tmp/kubectl-edit-42.yaml"`,
				"error: Edit cancelled, no valid changes were saved.",
			},
		},
		{
			name:       "no editor",
			transcript: "Error from server (NotFound): configmaps \"gone\" not found\r\n",
			want:       []string{`Error from server (NotFound): configmaps "gone" not found`},
		},
		{
			name:       "text written over with a carriage return",
			transcript: "\x1b[33mWarning:\x1b[0m waiting\r\x1b[Kdeployment.apps/web edited\r\n\r\n",
			want:       []string{"deployment.apps/web edited"},
		},
		{
			name:       "nothing",
			transcript: editor,
			want:       nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := OutputLines(tc.transcript); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("OutputLines = %q, want %q", got, tc.want)
			}
		})
	}
}
