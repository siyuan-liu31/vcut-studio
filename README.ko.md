# VCut Studio

**바닷가에서 찍은 그 장면, 파일 이름까지 기억해야 할까요?**

[简体中文](README.md) · [English](README.en.md) · [日本語](README.ja.md) · [한국어](README.ko.md)

폴더 이름과 태그로 후보를 좁히고, 스크린샷 한 장으로 비슷한 장면을 찾아 필요한 몇 초만 이어 붙이세요. 원본은 제자리에 그대로 둡니다.

**오프라인 검색** · **Go 실행 파일 하나** · **JSON 출력** · **[MIT](LICENSE)**

## 소스에서 빌드

Git과 Go 1.25 이상이 필요합니다. 다음 명령은 macOS와 Linux용입니다. Windows에서는 `go build -trimpath -o vcut.exe .`로 빌드하고 `.\vcut.exe version`으로 확인하세요. [설치 안내](README.md#安装-vcut) · [편집 Skill](https://github.com/siyuan-liu31/manjian-skill)

```sh
git clone https://github.com/siyuan-liu31/vcut-studio.git
cd vcut-studio
go build -trimpath -o vcut .
./vcut version
```

## 2초짜리 영상부터 만들어 보기

압축을 푼 폴더에서 [데모](examples/demo.py)를 실행하세요. Python 3, libx264를 지원하는 FFmpeg, ffprobe가 필요합니다. Windows에서는 `python examples/demo.py --bin .\vcut.exe`를 사용하세요.

```sh
python3 examples/demo.py --bin ./vcut
```

```text
1. Find    IMG_0042.mp4
2. Match   IMG_0042.mp4
3. Cut     vcut-demo.mp4 · 2.00 s
```

데모는 임시 폴더에 무음 영상 두 개를 만들고 태그를 붙인 뒤, 정지 화면으로 원본을 다시 찾습니다. 2초에서 3초까지의 장면 뒤에 첫 1초를 붙인 MP4만 남습니다. 같은 이름의 파일이 있으면 `--output another.mp4`로 출력 이름을 바꾸세요.

## 내 영상으로 시작하기

macOS와 Linux는 ARM64 및 x64, Windows는 x64용 실행 파일을 제공합니다. 실행 파일을 PATH에 등록된 폴더에 넣으세요. 소스에서 빌드하려면 Go 1.25 이상으로 프로젝트 루트에서 `go build -trimpath -o vcut .`을 실행하세요. Windows의 출력 이름은 `vcut.exe`입니다. 실행 파일은 서명되지 않았으니 배포처와 SHA256SUMS를 확인하세요.

**1. 영상 폴더를 고릅니다.** 기본 검색에는 vcut만 필요합니다. `./Footage`를 내 폴더로 바꾸세요. 파일 이름이 숫자뿐이어도 상위 폴더 이름이 ‘바닷가’라면 검색할 수 있습니다.

```sh
vcut index ./Footage --name trip
vcut find 바닷가 --index trip --limit 3
```

**2. 기억하고 싶은 순간에 태그를 붙입니다.** CLIP_ID를 검색 결과의 id로 바꾸세요. 태그는 인덱스에 저장되며 파일 이름은 바뀌지 않습니다.

```sh
vcut tag CLIP_ID --index trip --add 역광 후보
vcut find "바닷가 역광" --index trip
```

**3. 정지 화면으로 비슷한 장면을 찾습니다.** FFmpeg와 ffprobe를 설치한 뒤 기존 인덱스에 화면 정보를 추가하세요. 이미지와 동영상 경로는 실제 파일에 맞게 바꾸세요.

```sh
vcut index --refresh --name trip --visual
vcut similar still.jpg --index trip --limit 3
vcut media cut ./Footage/IMG_0042.mp4 3:5,0:1 pick.mp4
```

마지막 명령은 3초부터 5초까지의 장면 뒤에 첫 1초를 붙입니다. 유사도 검색은 영상에서 세 프레임을 뽑아 화면의 색상 분포를 비교합니다. 구도와 색감으로 후보를 좁힌 뒤 인물과 동작은 직접 확인하세요.

## 작업별 명령

| 작업 | 명령 | 준비 사항 |
| --- | --- | --- |
| 저장 없이 스캔 결과 확인 | `vcut index ./Footage --name test --dry-run` | vcut만 필요 |
| 동의어 추가 | `vcut index --refresh --name trip --profile @examples/keywords.json` | [사전 예시](examples/keywords.json) |
| 길이로 필터링 | `vcut find --index trip --max-seconds 4` | 인덱스 생성 시 --probe 또는 --visual |
| 의존성 확인 | `vcut deps visual` | 누락된 도구와 설치 방법 표시 |
| 모션 그래픽 프로젝트 검사 | `vcut hf check ./demo` | HyperFrames |
| 무음 4K 업스케일 및 프레임 보간 설정 확인 | `vcut enhance in.mp4 out.mp4 --topaz-preset ./uhd.json` | macOS · Topaz Video AI 7 + SVFI · `vcut help enhance` |
| 젠잉 프로젝트 목록 | `vcut list` | 剪映 데스크톱 앱과 공식 MCP |

기존 Manjian 환경에서는 원래 검색 경로가 유지됩니다. 새 인덱스를 지정할 때만 `--index`를 사용하세요. 기본 저장 위치는 `~/.local/share/vcut/indexes`입니다. 로컬 경로와 태그, 화면 특징 정보가 포함되므로 공개하지 마세요.

## Codex로 사용하기

`vcut update --only skill --apply`로 내장 스킬만 설치할 수 있습니다. 젠잉에 연결하려면 `vcut install --skill --codex`를 실행한 다음 새 대화에서 요청하세요.

> $vcut으로 trip에서 ‘역광’ 태그가 붙은 4초 이하 영상 세 개를 찾아 줘. 경로와 길이만 보여 줘.

로컬 검색 결과가 없어도 자동으로 클라우드에 질의하지 않습니다. Quark, 剪映, LibTV 등 외부 서비스는 데이터 전송이나 비용이 발생할 수 있습니다. 현재 CLI 도움말과 일부 오류 메시지는 중국어로 표시됩니다.

[인덱스 안내](docs/local-index.md) · [외부 도구 연동](docs/integrations.md) · [기여 방법](CONTRIBUTING.md) · [변경 내역](CHANGELOG.md)
