<p align="center">
  <img src="docs/brand/vcut.svg" width="184" height="184" alt="VCut Studio のロゴ。フィルムと再生マークを組み合わせた V">
</p>

<h1 align="center">VCut Studio</h1>

<p align="center">
  <a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a>
</p>

**海辺で撮ったあのカット。ファイル名まで覚えていますか？**

**[VCut v0.10.0 をダウンロード](https://github.com/siyuan-liu31/vcut-studio/releases/tag/v0.10.0)** · macOS / Windows / Linux

**v0.10.0** · `vcut editor` で設定を確認し、[タイムライン](docs/otioz.md)を OTIOZ、STDraft、MP4 に書き出せます。

**カットをまとめて検索。** 対応する Manjian 環境で `vcut find --source clips --batch shots.json --suggest --compact` を実行すると、条件に一致した結果と追加候補を分けて確認できます。オプションは `vcut help find` を参照してください。

**参照動画の色を別の動画にも。** スタイルをローカルに保存し、強度を比較できます。素材を替えるとショットごとに再照合します。　[スタイルの導入](docs/color.md#本机调色风格库) · [任意の視覚モデル](docs/color.md#安装可选模型)

[モデルの導入手順](docs/anime.md)に従って、RIFE 4.26 でフレームを補間し、AnimeVideo V3 で 4K に拡大できます。モデルは別途用意してください。既存の索引はそのまま使えます。

OS と CPU に合うファイルを選び、SHA256SUMS で検証してから展開します。バイナリは未署名です。ビルド済みのパッケージを使う場合、Go は不要です。

フォルダー名やタグから候補を絞り、手元の静止画に近い映像を探して、必要な数秒だけを切り出せます。元の動画は移動も変更もしません。

**オフライン検索** · **Go 製の単一バイナリ** · **JSON 出力** · **[MIT](LICENSE)**

[インストール](#ソースからビルド) · [編集を試す](#まずは-2-秒の動画を作ってみる) · [Codex で使う](#codex-で使う) · [AnimeFlow](https://github.com/siyuan-liu31/animeflow/blob/main/README.ja.md)

`vcut voice convert` で[歌声をローカル変換](docs/voice.md)し、伴奏を残すか、ボーカルだけを書き出せます。別途必要なモデル環境は `vcut deps voice` で確認できます。

VCut は [CapCut のクラウド編集](docs/capcut.md)に対応しています。`vcut capcut doctor` で接続を確認できます。

## イラストからグリーンバック MP4 を作る

1 枚の立ち絵を元の解像度で動画にします。2 行目は既存のアニメーション WebP 用です。`--run` を省くと事前確認できます。

```sh
vcut animate portrait.png green.mp4 --talk 23 --run
vcut animate previous.webp edit.mp4 --from-webp --run
```

テストでは、逆光のポートレートを 890 × 500、瞳のアップを 1920 × 1080 で出力しました。どちらも 20 fps で全 100 フレームです。 [設定](docs/animate.md)

## 色調スタイルを保存する

VCut と FFmpeg を用意し、ref.mp4 を参照動画、shot.mp4 を未調整の素材に置き換えます。基本機能にモデルは不要です。

```sh
vcut deps color
vcut color style save Night --reference ref.mp4 --run
vcut color style list
vcut color preview shot.mp4 --style Night --output review.html --run
vcut color apply shot.mp4 --style Night --output graded.mp4 --run
```

初期状態のライブラリは空です。`vcut color style default Night --run` で既定に設定できます。保存済みの設定は `vcut color style save MyLook --grade look.json --run` で読み込みます。視覚モデルを導入後、参照動画の保存時に `--vision full` を加えると内容と構図も考慮します。

## 画質の比較

**60 fps なのに振り向きがぎこちないのはなぜ？** 4分の1の速度で、目線と前髪の動きに注目してください。左は元映像から直接フレームを選んだため、同じ絵が続きます。右は余分な重複を取り除いて動きを補間し、元のビートに合わせてフレームを選んでからアップスケールした映像です。

![振り向く動きの比較。左が処理前、右が処理後。ともに4分の1の速度](docs/showcase/turn.webp)

[完成作のプレビューと確認の流れ](https://github.com/siyuan-liu31/animeflow/blob/main/README.ja.md#確認の流れ)もご覧ください。フィルターと色調補正を反映したラフカットを確認してから、採用したショットを仕上げます。

<details>
<summary><b>目元と毛先を拡大</b> · 4K の映像に寄っても線を鮮明に保つには？</summary>

同じフレームを比較しています。左は補間後にそのまま切り出した画像です。右は採用した26フレームだけを Topaz Proteus v4 で 8K に拡大し、同じ構図で切り出しました。2倍の拡大には Topaz 付属の FFmpeg を使っています。VCut の現行 UHD プリセットの出力は最大 4K です。

![補間のみの目元と、補間後にアップスケールした目元の比較](docs/showcase/detail.webp)

</details>

*無音プレビューは非商用の展示のみ許諾されており、MIT ライセンスの対象外です。SVFI と Topaz は別途インストールが必要です。*

## ソースからビルド

Git と Go 1.27.5 以上を用意します。以下は macOS と Linux 用です。Windows では `go build -trimpath -o vcut.exe .` でビルドし、`.\vcut.exe version` で確認します。[インストール手順](README.zh-CN.md#安装-vcut) · [AnimeFlow](https://github.com/siyuan-liu31/animeflow/blob/main/README.ja.md)

```sh
git clone https://github.com/siyuan-liu31/vcut-studio.git
cd vcut-studio
go build -trimpath -o vcut .
./vcut version
```

## まずは 2 秒の動画を作ってみる

展開したフォルダーで [デモ](examples/demo.py)を実行します。Python 3、libx264 対応の FFmpeg、ffprobe が必要です。Windows では `python examples/demo.py --bin .\vcut.exe` を使います。

```sh
python3 examples/demo.py --bin ./vcut
```

```text
1. Find    IMG_0042.mp4
2. Match   IMG_0042.mp4
3. Cut     vcut-demo.mp4 · 2.00 s
```

一時フォルダーに無音のテスト動画を 2 本作り、タグを付け、静止画から元の動画を探します。最後に 2〜3 秒の部分と冒頭 1 秒をつなぎます。残るのは完成した MP4 だけです。同名ファイルがある場合は `--output another.mp4` で別名を指定します。

## 自分の素材で試す

macOS と Linux は ARM64・x64、Windows は x64 向けです。実行ファイルを PATH の通った場所に置いてください。ソースからビルドする場合は Go 1.27.5 以上で `go build -trimpath -o vcut .` を実行します。Windows の出力名は `vcut.exe` です。バイナリは未署名のため、配布元と SHA256SUMS を確認してください。

**1. 素材フォルダーを選ぶ。** 基本検索は vcut 単体で使えます。`./Footage` を自分のフォルダーに置き換えてください。「海辺」フォルダーにある連番ファイルも検索できます。

```sh
vcut index ./Footage --name trip
vcut find 海辺 --index trip --limit 3
```

**2. 印象に残った場面にタグを付ける。** CLIP_ID を検索結果の id に置き換えます。タグはインデックスに保存されます。

```sh
vcut tag CLIP_ID --index trip --add 逆光 候補
vcut find "海辺 逆光" --index trip
```

**3. 静止画から似たカットを探す。** FFmpeg と ffprobe を用意し、同じライブラリに映像の特徴を追加します。画像と動画のパスは実際のものに変更してください。

```sh
vcut index --refresh --name trip --visual
vcut similar still.jpg --index trip --limit 3
vcut media cut ./Footage/IMG_0042.mp4 3:5,0:1 pick.mp4
```

最後のコマンドは 3〜5 秒の部分に冒頭 1 秒をつなぎます。類似検索では動画から 3 枚のフレームを抽出し、画面内の色の分布を比較します。構図や色調で候補を絞り、人物や動作は映像を見て確認してください。

## 目的別の使い方

| 目的 | コマンド | 補足 |
| --- | --- | --- |
| 書き込まずに確認 | `vcut index ./Footage --name test --dry-run` | vcut 単体 |
| 類義語を登録 | `vcut index --refresh --name trip --profile @examples/keywords.json` | [辞書の例](examples/keywords.json) |
| 長さで絞り込む | `vcut find --index trip --max-seconds 4` | 作成時に --probe または --visual |
| 必要なツールを確認 | `vcut deps visual` | 不足分と導入方法を表示 |
| モーションの確認 | `vcut hf check ./demo` | HyperFrames |
| アニメの補間と 4K 拡大を事前確認 | `vcut enhance in.mp4 out.mp4 --engine anime --style 2d` | [導入手順](docs/anime.md) · `vcut deps anime` |
| 無音の 4K 拡大とフレーム補間の設定を確認 | `vcut enhance in.mp4 out.mp4 --topaz-preset ./uhd.json` | macOS · Topaz Video AI 7 + SVFI · `vcut help enhance` |
| 剪映のプロジェクト一覧 | `vcut list` | 剪映デスクトップ版と公式 MCP |

Manjian を設定済みの場合は従来の検索先が優先されます。新しいライブラリを検索するときは `--index` を付けてください。既定の保存先は `~/.local/share/vcut/indexes` です。パス、タグ、画像の特徴量が含まれるため、公開しないでください。

## Codex で使う

`vcut update --only skill --apply` で付属のスキルだけを導入できます。剪映にも接続する場合は `vcut install --skill --codex` を実行し、新しい会話で依頼します。

> $vcut で trip から「逆光」タグの付いた 4 秒以内の動画を 3 本探して。パスと長さだけ教えて。

ローカル検索で見つからなくても自動でクラウドに問い合わせることはありません。Quark、剪映、LibTV などの外部サービスを選ぶと、データ送信や料金が発生する場合があります。現在、コマンドのヘルプと一部のエラー表示は中国語です。

[索引の仕様](docs/local-index.md) · [外部連携](docs/integrations.md) · [開発に参加する](CONTRIBUTING.md) · [変更履歴](CHANGELOG.md)
