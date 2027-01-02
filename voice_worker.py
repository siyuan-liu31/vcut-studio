"""Local Kim Vocal 2 / Seed-VC adapter. Model installation is external to VCut."""
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys

RATE = 44100
MODEL = Path("Kim_Vocal_2.onnx")
KIM_SHA = "ce74ef3b6a6024ce44211a07be9cf8bc6d87728cc852a68ab34eb8e58cde9c8b"


def check():
    if sys.version_info < (3, 11):
        raise ValueError("Seed-VC adapter requires Python 3.11 or newer")
    missing = [n for n in ("numpy", "scipy", "soundfile", "onnxruntime", "torch",
                            "torchaudio", "librosa", "transformers", "yaml")
               if not importlib.util.find_spec(n)]
    for name in ("inference.py", "local.yml", "lengths.txt", "hf_utils.py",
                 "modules/commons.py", MODEL):
        if not Path(name).is_file() or not Path(name).stat().st_size:
            missing.append(str(name))
    if missing:
        raise ValueError("Missing: " + ", ".join(missing))
    weights = Path("lengths.txt").read_text().splitlines()
    if not weights:
        raise ValueError("Empty model manifest")
    for line in weights:
        repo, filename, size, _ = line.split()
        path = Path("models", repo, filename)
        if path.stat().st_size != int(size):
            raise ValueError(f"Invalid model size: {path}")
    return {"ready": True}


def read_audio(path, start, duration, channels):
    cmd = ["ffmpeg", "-nostdin", "-v", "error", "-xerror", "-protocol_whitelist", "file",
           "-ss", str(start), "-i", path, "-map", "0:a:0"]
    if duration:
        cmd.extend(["-t", str(duration)])
    raw = subprocess.check_output(cmd + ["-ar", str(RATE), "-ac", str(channels),
                                         "-f", "f32le", "pipe:1"])
    x = np.frombuffer(raw, dtype="<f4").reshape(-1, channels)
    if len(x) < RATE or not np.isfinite(x).all() or np.max(np.abs(x)) < 1e-5:
        raise ValueError("Need at least one second of non-silent, finite audio: " + path)
    return x


def isolate(mix):
    """Stereo MDX spectrum, 256 frames per window with 50% overlap."""
    import onnxruntime as ort
    with MODEL.open("rb") as f:
        if hashlib.file_digest(f, "sha256").hexdigest() != KIM_SHA:
            raise ValueError("Kim Vocal 2 hash mismatch")
    opts = ort.SessionOptions()
    opts.intra_op_num_threads = 4
    opts.inter_op_num_threads = 1
    net = ort.InferenceSession(str(MODEL), opts, providers=["CPUExecutionProvider"])
    key = net.get_inputs()[0].name
    fft, stride = 7680, 1024
    length = stride * 255
    hop = length // 2
    args = dict(fs=RATE, nperseg=fft, noverlap=fft-stride)
    taper = np.hanning(length).astype("float32")
    # The two half-window weights sum to approximately one. Divide by the
    # exact sum so the overlap introduces no gain modulation.
    total = taper[:hop] + taper[hop:]
    taper[:hop] /= total
    taper[hop:] /= total
    padded = np.pad(mix.T, ((0, 0), (hop, length)), mode="reflect")
    vocal = np.zeros_like(padded)
    for pos in range(0, len(mix)+hop, hop):
        block = slice(pos, pos+length)
        spec = signal.stft(padded[:, block], **args)[2] * (fft / 2)
        features = np.stack([spec.real[:, :3072], spec.imag[:, :3072]], axis=1)
        features = features.reshape(1, 4, 3072, 256)
        positive = net.run(None, {key: features})[0]
        negative = net.run(None, {key: -features})[0]
        estimate = ((positive-negative) * (1.009 / fft))[0]
        spec.fill(0)
        spec[:, :3072] = estimate[::2] + 1j * estimate[1::2]
        vocal[:, block] += signal.istft(spec, **args)[1] * taper
    return vocal[:, hop:hop+len(mix)].T


def envelope(track):
    blocks = track[:len(track)//441*441].reshape(-1, 441)
    energy = np.log(np.maximum(1e-5, np.mean(blocks**2, axis=1)))
    return energy - energy.mean()


def align(converted, original):
    if abs(len(converted)-len(original)) > RATE * 0.15:
        raise ValueError("Unexpected Seed-VC duration drift")
    a, b = envelope(converted), envelope(original)
    corr = signal.correlate(a, b)
    lag = signal.correlation_lags(len(a), len(b))
    region = np.abs(lag) <= 12
    best = int(lag[region][corr[region].argmax()])
    if corr[region].max() <= 0.2 * np.linalg.norm(a) * np.linalg.norm(b):
        best = 0
    skip = best * 441
    track = converted[max(skip, 0):]
    return np.pad(track, (max(-skip, 0), max(0, len(original)+skip-len(converted))))[:len(original)], best*10


def save(path, data):
    if not np.isfinite(data).all():
        raise ValueError("Non-finite sample in output")
    gain = min(1.0, 0.95 / max(float(np.abs(data).max()), 1e-8))
    sf.write(path, data*gain, RATE, subtype="PCM_24")
    info = sf.info(path)
    if (info.frames, info.samplerate, info.channels) != (len(data), RATE, data.shape[1]):
        raise ValueError("WAV verification failed")
    return gain


# Only the explicitly configured runtime supplies inference code. The input
# directory must never participate in Python module discovery.
SEED_ENTRY = """
import hashlib, os, runpy, sys
from pathlib import Path
sys.path.insert(0, os.getcwd())
import torch
import hf_utils

torch.manual_seed(27)
torch.set_num_threads(5)
weights = {}
for line in Path('lengths.txt').read_text().splitlines():
    repo, name, size, expected = line.split()
    path = Path('models', repo, name)
    with path.open('rb') as f:
        if hashlib.file_digest(f, 'sha256').hexdigest() != expected:
            raise ValueError(f'Invalid checksum for {name}')
    weights[repo, name] = str(path)

def offline(repo_id, model_filename, config_filename=None):
    path = weights[repo_id, model_filename]
    return (path, 'local.yml') if config_filename else path

hf_utils.load_custom_model_from_hf = offline
runpy.run_path('inference.py', run_name='__main__')
"""


def convert(request):
    plan, dest = request["plan"], request["stage"]
    work = Path(dest["output"]).parent
    ref = read_audio(plan["reference"], 0, 25, 1)
    track = read_audio(request["input"], plan["start"], plan["duration"], 2)
    if plan["separate"]:
        voice = isolate(track)
        backing = track - voice
    else:
        voice = track
    original = voice.mean(axis=1)
    peak = float(np.abs(original).max())
    if not np.isfinite(peak) or peak < 1e-5:
        raise ValueError("No usable vocal")
    sf.write(work/"source.wav", original * (0.85/peak), RATE, subtype="FLOAT")
    sf.write(work/"reference.wav", ref, RATE, subtype="FLOAT")
    env = dict(os.environ, HF_HUB_OFFLINE="1", TRANSFORMERS_OFFLINE="1",
               HF_HUB_DISABLE_TELEMETRY="1", PYTORCH_ENABLE_MPS_FALLBACK="1",
               MPLCONFIGDIR=str(work/"mpl"))
    subprocess.run([sys.executable, "-I", "-B", "-X", "utf8", "-c", SEED_ENTRY,
                    "--source", work/"source.wav", "--target", work/"reference.wav",
                    "--output", work, "--diffusion-steps", str(plan["steps"]),
                    "--f0-condition", "True", "--auto-f0-adjust", "False",
                    "--semi-tone-shift", "0", "--fp16", "False",
                    "--inference-cfg-rate", "1.25"], env=env, stdout=sys.stderr, check=True)
    result, = work.glob("vc_*.wav")
    raw, sr = sf.read(result, dtype="float32")
    if sr != RATE or raw.ndim != 1 or not np.isfinite(raw).all() or np.abs(raw).max() < 1e-5:
        raise ValueError("Invalid converted vocal")
    aligned, offset = align(raw, original)
    # Match vocal energy to the original stem before adding stereo accompaniment.
    level = np.sqrt(np.mean(original**2) / max(float(np.mean(aligned**2)), 1e-12))
    stem = (aligned * level).reshape(-1, 1)
    if "vocalOutput" in dest:
        save(dest["vocalOutput"], stem)
    audio = backing + stem if plan["mix"] else stem
    gain = save(dest["output"], audio)
    return {"samples": len(audio), "sampleRate": RATE, "channels": audio.shape[1],
            "offsetMs": offset, "gain": gain, "referenceSeconds": len(ref)/RATE}


if __name__ == "__main__":
    request = json.load(sys.stdin)
    if request.get("check"):
        print(json.dumps(check()))
    else:
        import numpy as np
        import soundfile as sf
        from scipy import signal
        print(json.dumps(convert(request), allow_nan=False))
