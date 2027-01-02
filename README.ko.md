<p align="center">
  <img src="docs/brand/vcut.svg" width="184" height="184" alt="필름과 재생 버튼으로 V를 표현한 VCut Studio 로고">
</p>

<h1 align="center">VCut Studio</h1>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a>
</p>

**바닷가에서 찍은 그 장면, 파일 이름까지 기억해야 할까요?**

**[VCut v0.10.0 다운로드](https://github.com/siyuan-liu31/vcut-studio/releases/tag/v0.10.0)** · macOS / Windows / Linux

**v0.10.0** · `vcut editor`로 설정을 확인하고 [타임라인](docs/otioz.md)을 OTIOZ, STDraft 또는 MP4로 내보내세요.

**여러 컷을 한 번에 검색하세요.** 호환되는 Manjian 환경에서 `vcut find --source clips --batch shots.json --suggest --compact`를 실행하면 조건에 맞는 결과와 추가 후보를 구분해 볼 수 있습니다. 자세한 옵션은 `vcut help find`에서 확인하세요.

**레퍼런스 영상의 색감을 다른 영상에도 적용하세요.** 스타일을 로컬에 저장하고 강도를 비교할 수 있습니다. 영상이 바뀌면 장면마다 다시 매칭합니다.　[스타일 설치 방법](docs/color.md#本机调色风格库) · [선택적 시각 모델](docs/color.md#安装可选模型)

[모델 설치 안내](docs/anime.md)에 따라 RIFE 4.26으로 프레임을 보간한 뒤 AnimeVideo V3로 4K까지 확대할 수 있습니다. 모델은 별도로 설치하세요. 기존 색인은 그대로 사용할 수 있습니다.

운영체제와 CPU에 맞는 파일을 선택하고 SHA256SUMS로 검증한 뒤 압축을 푸세요. 실행 파일은 서명되지 않았습니다. 빌드된 패키지를 사용하면 Go를 설치할 필요가 없습니다.

폴더 이름과 태그로 후보를 좁히고, 스크린샷 한 장으로 비슷한 장면을 찾아 필요한 몇 초만 이어 붙이세요. 원본은 제자리에 그대로 둡니다.

**오프라인 검색** · **Go 실행 파일 하나** · **JSON 출력** · **[MIT](LICENSE)**

[설치](#소스에서-빌드) · [편집 예제](#2초짜리-영상부터-만들어-보기) · [Codex에서 사용](#codex로-사용하기) · [AnimeFlow](https://github.com/siyuan-liu31/animeflow/blob/main/README.ko.md)

`vcut voice convert`로 [로컬에서 노래 음색을 변환](docs/voice.md)하고 반주를 유지하거나 보컬만 내보낼 수 있습니다. 별도 모델 환경은 `vcut deps voice`로 확인하세요.

VCut은 [CapCut 클라우드 편집](docs/capcut.md)을 지원합니다. `vcut capcut doctor`로 연결을 확인하세요.

## 일러스트 한 장으로 그린 스크린 MP4 만들기

첫 명령은 원본 해상도로 영상을 만듭니다. 두 번째 명령은 기존 애니메이션 WebP를 변환합니다. `--run`을 빼면 실행 계획을 확인할 수 있습니다.

```sh
vcut animate portrait.png green.mp4 --talk 23 --run
vcut animate previous.webp edit.mp4 --from-webp --run
```

테스트에서 역광 인물 사진은 890 × 500, 눈 클로즈업은 1920 × 1080으로 내보냈습니다. 두 영상 모두 20 fps로 총 100프레임입니다. [설정](docs/animate.md)

## 색상 스타일 저장

VCut과 FFmpeg를 설치하고 ref.mp4와 shot.mp4를 레퍼런스 영상과 원본 영상으로 바꾸세요. 기본 모드에는 모델이 필요 없습니다.

```sh
vcut deps color
vcut color style save Night --reference ref.mp4 --run
vcut color style list
vcut color preview shot.mp4 --style Night --output review.html --run
vcut color apply shot.mp4 --style Night --output graded.mp4 --run
```

처음에는 라이브러리가 비어 있습니다. `vcut color style default Night --run`으로 기본값을 설정하세요. 저장한 설정은 `vcut color style save MyLook --grade look.json --run`으로 가져옵니다. 시각 모델 설치 후 참조 영상 저장 시 `--vision full`을 추가하면 장면 내용과 구도도 비교합니다.

## 화질 비교

**60 fps인데도 돌아보는 동작이 끊겨 보이는 이유는 뭘까요?** 4분의 1 속도로 눈동자와 앞머리의 움직임을 비교해 보세요. 왼쪽은 원본에서 바로 프레임을 골라 같은 그림이 반복됩니다. 오른쪽은 불필요한 중복을 제거하고 동작을 보간한 다음 원래 박자에 맞춰 프레임을 골라 업스케일한 결과입니다.

![돌아보는 동작의 4분의 1 속도 비교. 왼쪽은 처리 전, 오른쪽은 처리 후](docs/showcase/turn.webp)

[완성본 미리보기와 검토 과정](https://github.com/siyuan-liu31/animeflow/blob/main/README.ko.md#검토-과정)도 살펴보세요. 필터와 색보정을 적용한 가편집본을 확인한 뒤 선택한 장면을 다듬습니다.

<details>
<summary><b>눈매와 머리카락 확대 비교</b> · 4K 영상을 확대해도 선을 또렷하게 유지하려면?</summary>

같은 프레임을 비교했습니다. 왼쪽은 보간 직후 화면을 잘라낸 결과입니다. 오른쪽은 선택한 26프레임만 Topaz Proteus v4로 8K까지 확대한 뒤 같은 구도로 잘라냈습니다. 이 예시에서는 Topaz에 포함된 FFmpeg로 2배 업스케일했습니다. VCut의 현재 UHD 프리셋은 최대 4K까지 출력합니다.

![보간만 한 눈매와 보간 후 업스케일한 눈매 비교](docs/showcase/detail.webp)

</details>

*무음 미리보기는 비상업적 전시 용도로만 허가되었으며 MIT 라이선스 적용 대상에서 제외됩니다. SVFI와 Topaz는 별도로 설치해야 합니다.*

## 소스에서 빌드

Git과 Go 1.27.5 이상이 필요합니다. 다음 명령은 macOS와 Linux용입니다. Windows에서는 `go build -trimpath -o vcut.exe .`로 빌드하고 `.\vcut.exe version`으로 확인하세요. [설치 안내](README.zh-CN.md#安装-vcut) · [AnimeFlow](https://github.com/siyuan-liu31/animeflow/blob/main/README.ko.md)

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

macOS와 Linux는 ARM64 및 x64, Windows는 x64용 실행 파일을 제공합니다. 실행 파일을 PATH에 등록된 폴더에 넣으세요. 소스에서 빌드하려면 Go 1.27.5 이상으로 프로젝트 루트에서 `go build -trimpath -o vcut .`을 실행하세요. Windows의 출력 이름은 `vcut.exe`입니다. 실행 파일은 서명되지 않았으니 배포처와 SHA256SUMS를 확인하세요.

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
| 애니메이션 보간 및 4K 확대 사전 확인 | `vcut enhance in.mp4 out.mp4 --engine anime --style 2d` | [설치 안내](docs/anime.md) · `vcut deps anime` |
| 무음 4K 업스케일 및 프레임 보간 설정 확인 | `vcut enhance in.mp4 out.mp4 --topaz-preset ./uhd.json` | macOS · Topaz Video AI 7 + SVFI · `vcut help enhance` |
| 젠잉 프로젝트 목록 | `vcut list` | 剪映 데스크톱 앱과 공식 MCP |

기존 Manjian 환경에서는 원래 검색 경로가 유지됩니다. 새 인덱스를 지정할 때만 `--index`를 사용하세요. 기본 저장 위치는 `~/.local/share/vcut/indexes`입니다. 로컬 경로와 태그, 화면 특징 정보가 포함되므로 공개하지 마세요.

## Codex로 사용하기

`vcut update --only skill --apply`로 내장 스킬만 설치할 수 있습니다. 젠잉에 연결하려면 `vcut install --skill --codex`를 실행한 다음 새 대화에서 요청하세요.

> $vcut으로 trip에서 ‘역광’ 태그가 붙은 4초 이하 영상 세 개를 찾아 줘. 경로와 길이만 보여 줘.

로컬 검색 결과가 없어도 자동으로 클라우드에 질의하지 않습니다. Quark, 剪映, LibTV 등 외부 서비스는 데이터 전송이나 비용이 발생할 수 있습니다. 현재 CLI 도움말과 일부 오류 메시지는 중국어로 표시됩니다.

[인덱스 안내](docs/local-index.md) · [외부 도구 연동](docs/integrations.md) · [기여 방법](CONTRIBUTING.md) · [변경 내역](CHANGELOG.md)
