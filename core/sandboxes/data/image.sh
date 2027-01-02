# Makes the starting image, as root in a new sandbox. qbs puts the versions above this line.
# What is only needed meanwhile goes to memory: space once written would stay taken in every
# sandbox that starts from the image.
set -eu
export DEBIAN_FRONTEND=noninteractive
for folder in /tmp /var/lib/apt/lists /var/cache/apt; do mount -t tmpfs tmpfs "$folder"; done
apt-get update -q
apt-get install -y -q --no-install-recommends ca-certificates curl
useradd --create-home --uid 1000 --shell /bin/bash worker

# Each maker's own installer checks what it downloads. Nobody is signed in to anything here.
get() { name=$1 from=$2; shift 2; curl -fsSL --retry 3 "$from" -o "/tmp/$name.sh" && runuser -u worker -- env HOME=/home/worker CODEX_NON_INTERACTIVE=1 bash "/tmp/$name.sh" "$@" >"/tmp/$name.log" 2>&1 || { cat "/tmp/$name.log" >&2; return 1; }; }
get claude https://claude.ai/install.sh "$CLAUDE" & claude=$!
get codex https://chatgpt.com/codex/install.sh --release "$CODEX" & codex=$!
get opencode https://opencode.ai/install --version "$OPENCODE" --no-modify-path & opencode=$!
apt-get install -y -q --no-install-recommends git git-lfs openssh-client ripgrep jq procps less unzip xz-utils python3 sudo iproute2 fonts-liberation fonts-dejavu-core
wait $claude; wait $codex; wait $opencode

# Git LFS shows the large files that a copy has, and the pointer of any other. It asks no server: what
# would fetch one is a program that does nothing.
git lfs install --system --skip-repo
git config --system lfs.skipdownloaderrors true
git config --system lfs.standalonetransferagent none
git config --system lfs.customtransfer.none.path false

printf 'worker ALL=(ALL) NOPASSWD: ALL\n' >/etc/sudoers.d/worker
rm -rf /home/worker/.claude/downloads
ln -s /home/worker/.local/bin/* /home/worker/.opencode/bin/opencode /usr/local/bin/
# What qbs shares with a worker has it there.
ln -s /qbs-kit/bin/qbs /usr/local/bin/qbs
