package kubernetes

import (
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/briandowns/spinner"
	"github.com/civo/civogo"
	"github.com/civo/cli/utility"
)

// waitForClusterGone polls until GetKubernetesCluster reports the cluster is
// gone, or the timeout elapses. Dependent firewall/volume deletes need the
// cluster release to finish; without this wait the default cleanup path often
// warns. Transient API errors are retried until the deadline.
func waitForClusterGone(client *civogo.Client, id, name string) error {
	deadline := time.Now().Add(clusterDeleteWaitTimeout)

	var s *spinner.Spinner
	if humanReadableOutput() {
		s = spinner.New(spinner.CharSets[9], 100*time.Millisecond)
		s.Writer = os.Stderr
		s.Prefix = fmt.Sprintf("Waiting for Kubernetes cluster %s to finish deleting... ", name)
		s.Start()
		defer s.Stop()
	}

	for {
		_, err := client.GetKubernetesCluster(id)
		if err == nil {
			if time.Now().After(deadline) {
				return fmt.Errorf("timed out after %s waiting for cluster %s (%s) to disappear", clusterDeleteWaitTimeout, name, id)
			}
			time.Sleep(clusterDeleteWaitInterval)
			continue
		}
		if clusterIsGone(err) {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("timed out after %s waiting for cluster %s (%s) to disappear (last error: %v)", clusterDeleteWaitTimeout, name, id, err)
		}
		time.Sleep(clusterDeleteWaitInterval)
	}
}

// clusterIsGone reports whether err means the cluster no longer exists.
func clusterIsGone(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, civogo.DatabaseKubernetesClusterNotFoundError) {
		return true
	}
	var httpErr civogo.HTTPError
	if errors.As(err, &httpErr) && httpErr.Code == 404 {
		return true
	}
	return false
}

// deleteClusterVolume detaches (best-effort) then deletes a volume that belonged
// to a cluster. Call after waitForClusterGone so the API is more likely to allow it.
func deleteClusterVolume(client *civogo.Client, vol pendingVolume) error {
	_, _ = client.DetachVolume(vol.ID)
	_, err := client.DeleteVolume(vol.ID)
	return err
}

func warnVolumesListFailed(clusterName, errMsg string) {
	utility.Warning("could not list volumes for cluster %s before delete: %s. Attached volumes may be left behind with no leftover report", clusterName, errMsg)
}
