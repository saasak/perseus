"""Generate the formula only after verifying all four GitHub release assets."""
import hashlib
import json
from pathlib import Path
import re
import sys

tag = sys.argv[1]
if not re.fullmatch(r'v[0-9]+\.[0-9]+\.[0-9]+', tag):
    raise SystemExit('Expected vMAJOR.MINOR.PATCH')
version = tag[1:]
assets = {a['name']: a['digest'] for a in json.load(sys.stdin)['assets']}
base = f'https://github.com/saasak/perseus/releases/download/{tag}'
print(f'''class Pk < Formula
  desc "Manage Perseus Kluster identity and ingress on uncloud"
  homepage "https://github.com/saasak/perseus"
  version "{version}"
''')
for os, system in [('darwin', 'macos'), ('linux', 'linux')]:
    print(f'  on_{system} do')
    for arch, cpu in [('arm64', 'arm'), ('amd64', 'intel')]:
        name = f'pk_{version}_{os}_{arch}.tar.gz'
        digest = hashlib.sha256((Path('dist') / name).read_bytes()).hexdigest()
        if assets.get(name) != 'sha256:' + digest:
            raise SystemExit(f'Published digest mismatch for {name}')
        print(f'''    on_{cpu} do
      url "{base}/{name}"
      sha256 "{digest}"
    end''')
        if cpu == 'arm':
            print()
    print('  end\n')
print('''  def install
    bin.install "pk"
  end

  test do
    assert_equal "pk v#{version}", shell_output("#{bin}/pk --version").strip
  end
end''')
