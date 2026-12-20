"""Package only distributable files. Run build.sh first."""
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED
import hashlib, re

root = Path(__file__).resolve().parent
dist = root / 'dist'
version = re.search(r'const version = "([^"]+)"', (root / 'main.go').read_text()).group(1)
common = ['tools/install_vision.py', 'docs/color.md', 'tools/install_anime.py', 'docs/anime.md', 'docs/showcase/turn.webp', 'docs/showcase/detail.webp', 'README.md', 'README.en.md', 'README.ja.md', 'README.ko.md', 'docs/integrations.md', 'examples/demo.py', 'CONTRIBUTING.md', 'CHANGELOG.md', 'THIRD_PARTY_NOTICES.txt', 'LICENSE', 'examples/keywords.json', 'docs/local-index.md']
sources = ['color_style.go', 'color_style_test.go', 'color_cache.go', 'color_candidates.go', 'color_candidates_test.go', 'color_vision.go', 'color_vision_test.go', 'color_vision.py', 'color_reference.go', 'color_reference_test.go', 'color_finish.go', 'color_adaptive.go', 'color_stream.go', 'color_adaptive_test.go', 'color.go', 'color_model.go', 'color_media.go', 'color_preview.go', 'color_preview.html', 'color_test.go', 'main.go', 'parse.go', 'install.go', 'help.go', 'update.go', 'libtv.go',
           'captions.go', 'captions_test.go', 'topaz.go', 'svfi.go', 'enhance.go', 'enhance_test.go', 'retime.go', 'retime_test.go', 'anime.go', 'anime_test.go', 'anime_worker.py', 'index.go', 'local_search.go', 'index_test.go', 'find.go', 'plugins.go', 'media.go', 'plugins_test.go', 'run.go', 'vcut_test.go', 'go.mod', 'go.sum', 'package.json', 'package-lock.json',
           'skills/vcut/SKILL.md', 'skills/vcut/agents/openai.yaml',
           '.gitignore', 'build.sh', 'package.py', 'docs/llm-wiki.md', '.github/workflows/test.yml']
hashes = []
for platform in ['darwin-arm64', 'darwin-amd64', 'windows-amd64', 'linux-amd64', 'linux-arm64', 'source']:
    name = f'vcut-{version}-{platform}'
    output = dist / (name + '.zip')
    with ZipFile(output, 'w', ZIP_DEFLATED) as z:
        for item in common + (sources if platform == 'source' else []):
            path = root / item
            if path.resolve() != path or not path.is_file():
                raise ValueError(f"Unexpected package input: {item}")
            z.write(path, name + '/' + item)
        if platform != 'source':
            exe = 'vcut.exe' if platform.startswith('windows') else 'vcut'
            z.write(dist / platform / exe, name + '/' + exe)
    with ZipFile(output) as z:
        assert z.testzip() is None
    hashes.append(hashlib.sha256(output.read_bytes()).hexdigest() + '  ' + output.name)
(dist / 'SHA256SUMS').write_text('\n'.join(hashes) + '\n')
