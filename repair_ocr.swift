import Foundation
import Vision
import ImageIO

// One complete FFmpeg BMP per request, without extracting user frames to disk.
let input = FileHandle.standardInput
func scan() throws -> Bool {
    let header = input.readData(ofLength: 6)
    if header.isEmpty { return false }
    guard header.count == 6, header.prefix(2) == Data([66,77]) else { throw Failure.invalidImage }
    let size = header[2...5].reversed().reduce(0) { 256 * $0 + Int($1) }
    guard size > 54 && size <= 256*1024*1024 else { throw Failure.invalidImage }
    let data = header + input.readData(ofLength: size - 6)
    guard data.count == size,
          let source = CGImageSourceCreateWithData(data as CFData, nil),
          let image = CGImageSourceCreateImageAtIndex(source, 0, nil) else { throw Failure.invalidImage }
    let req = VNRecognizeTextRequest()
    req.recognitionLevel = .accurate
    req.recognitionLanguages = ["zh-Hans","en-US"]
    req.usesLanguageCorrection = false
    try VNImageRequestHandler(cgImage: image).perform([req])
    let hits = (req.results ?? []).compactMap { r -> [String: Any]? in
        guard let t = r.topCandidates(1).first else {return nil}
        let b = r.boundingBox.intersection(CGRect(x: 0, y: 0, width: 1, height: 1))
        guard !b.isEmpty else { return nil }
        return ["text": t.string, "confidence": t.confidence,
                "box": [b.minX,max(0,1-b.maxY),b.width,b.height]]
    }
    let bytes = try JSONSerialization.data(withJSONObject: hits)
    FileHandle.standardOutput.write(bytes + Data([10]))
    return true
}
enum Failure: Error {case invalidImage}
do {
    while try autoreleasepool(invoking: scan) {}
} catch {
    FileHandle.standardError.write(Data("Vision OCR: \(error)\n".utf8))
    exit(1)
}
