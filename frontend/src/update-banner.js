// createUpdateBanner returns the function that checks for a new release and
// shows the banner for it. The backend calls and the document are passed in
// so tests can replace them. A version the user dismissed is not shown again.
export function createUpdateBanner({ doc, checkForUpdate, installUpdate, openURL }) {
    const banner = doc.getElementById('update-banner');
    const text = doc.getElementById('update-text');
    const installBtn = doc.getElementById('update-install-btn');
    const openBtn = doc.getElementById('update-open-btn');
    const dismissBtn = doc.getElementById('update-dismiss-btn');
    let dismissedVersion = null;

    function show(info) {
        // A download in progress must not be reset by a periodic re-check.
        if (installBtn.disabled) return;

        text.textContent = `Version ${info.latest} is available.`;
        openBtn.onclick = () => openURL(info.url);
        dismissBtn.onclick = () => {
            dismissedVersion = info.latest;
            banner.hidden = true;
        };

        installBtn.hidden = !info.canInstall;
        openBtn.textContent = info.canInstall ? 'Release page' : 'Download';
        if (info.canInstall) {
            // On success the backend launches the installer and quits the
            // app, so this only needs to handle the failure path.
            installBtn.onclick = async () => {
                installBtn.disabled = true;
                text.textContent = `Downloading ${info.latest}…`;
                try {
                    await installUpdate();
                } catch (err) {
                    text.textContent = `Update failed: ${err}`;
                    installBtn.disabled = false;
                }
            };
        }
        banner.hidden = false;
    }

    // Failures (offline, rate limit) are ignored on purpose — nothing here is
    // worth interrupting the user for.
    return async function check() {
        try {
            const info = await checkForUpdate();
            if (info.available && info.latest !== dismissedVersion) show(info);
        } catch {
            // ignored, see above
        }
    };
}
