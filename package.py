"""Package only distributable files. Run build.sh first."""
from pathlib import Path
from zipfile import ZipFile, ZIP_DEFLATED
import hashlib, re

root = Path(__file__).resolve().parent
dist = root / 'dist'
version = re.search(r'const version = "([^"]+)"', (root / 'main.go').read_text()).group(1)
common = ['docs/voice.md', 'docs/animate.md', 'docs/effects.md', 'effects.json', 'docs/repair.md', 'tools/install_repair.py', 'docs/motion.md', 'tools/install_vision.py', 'docs/color.md', 'tools/install_anime.py', 'docs/anime.md', 'docs/showcase/turn.webp', 'docs/showcase/detail.webp', 'README.md', 'README.en.md', 'README.ja.md', 'README.ko.md', 'docs/integrations.md', 'examples/demo.py', 'CONTRIBUTING.md', 'CHANGELOG.md', 'THIRD_PARTY_NOTICES.txt', 'LICENSE', 'examples/keywords.json', 'docs/local-index.md']
sources = ['voice.go', 'voice_worker.py', 'voice_test.go', 'animate.go', 'animate_worker.py', 'animate_video.py', 'animate_player.js', 'animate_test.go', 'animate_test.py', 'effects.go', 'effects_worker.py', 'effects_test.go', 'effects_worker_test.py', 'repair_sttn.py', 'repair_sttn_test.py', 'repair_video.go', 'repair_video.py', 'repair_video_test.go', 'repair_video_test.py', 'repair.go', 'repair_ocr.swift', 'repair_lama.py', 'repair_test.go', 'motion.go', 'motion_worker.py', 'motion_test.go', 'motion_worker_test.py', 'color_style.go', 'color_style_test.go', 'color_cache.go', 'color_candidates.go', 'color_candidates_test.go', 'color_vision.go', 'color_vision_test.go', 'color_vision.py', 'color_reference.go', 'color_reference_test.go', 'color_finish.go', 'color_adaptive.go', 'color_stream.go', 'color_adaptive_test.go', 'color.go', 'color_model.go', 'color_media.go', 'color_preview.go', 'color_preview.html', 'color_test.go', 'main.go', 'parse.go', 'install.go', 'help.go', 'update.go', 'libtv.go',
           'captions.go', 'captions_test.go', 'topaz.go', 'svfi.go', 'enhance.go', 'enhance_test.go', 'retime.go', 'retime_test.go', 'anime.go', 'anime_test.go', 'anime_worker.py', 'index.go', 'local_search.go', 'index_test.go', 'find.go', 'find_retrieval_test.go', 'hybrid_test.go', 'plugins.go', 'media.go', 'plugins_test.go', 'run.go', 'vcut_test.go', 'go.mod', 'go.sum', 'package.json', 'package-lock.json',
           '.gitignore', 'build.sh', 'package.py', 'docs/llm-wiki.md', '.github/workflows/test.yml']
sources += ['editor.go', 'timeline.go', 'timeline_local.go', 'otioz.go', 'otioz_test.go']
common += ['docs/otioz.md']
sources += ['capcut.go', 'capcut_auth.go', 'capcut_plan.go', 'capcut_upload.go', 'capcut_test.go']
common += ['docs/capcut.md']
common += [
           'docs/brand/vcut.svg',
           'skills/vcut/SKILL.md', 'skills/vcut/agents/openai.yaml',
           'skills/remove-video-watermark/SKILL.md',
           'skills/remove-video-watermark/agents/openai.yaml',
           'skills/remove-video-watermark/references/restoration.md',
           'skills/remove-video-watermark/references/shot-repair.md',
           'skills/remove-video-watermark/scripts/check_seams.py',
]
common += ['README.zh-CN.md', 'skills/vcut/SKILL.zh-CN.md',
           'skills/remove-video-watermark/SKILL.zh-CN.md',
           'skills/remove-video-watermark/references/restoration.zh-CN.md',
           'skills/remove-video-watermark/references/shot-repair.zh-CN.md']
common += [f'docs/{name}.en.md' for name in
           ('anime', 'color', 'motion', 'effects', 'repair', 'integrations', 'local-index')]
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
