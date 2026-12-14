import Foundation

// Kiểu JSON của `howl <provider> status` (status.go).
struct QuotaWindow: Decodable, Hashable {
    let group: String?
    let label: String
    let usedPercent: Double
    let resetsAt: Date?
}

struct Quota: Decodable {
    let plan: String?
    let note: String?
    let windows: [QuotaWindow]?
}

struct Account: Decodable, Identifiable {
    var id: String { name }
    let name: String
    let email: String
    let dir: String
    let type: String
    var quota: Quota?
    let error: String?
    /// staleSince: quota là số cũ giữ lại từ lần lấy được gần nhất (lần này lỗi). App tự gán, không có trong JSON.
    var staleSince: Date?

    enum CodingKeys: String, CodingKey { case name, email, dir, type, quota, error }
}

struct Capabilities: Decodable {
    let add: Bool
    let api: Bool
    let overlay: Bool
    let mem: Bool?
}

struct ProviderStatus: Decodable {
    let provider: String
    let `default`: String
    let active: String
    let flags: String
    let capabilities: Capabilities
    /// memAccount: account claude-mem đang tóm tắt (nil = chưa cài claude-mem); memPinned: đã ghim bằng `howl claude mem`.
    let memAccount: String?
    let memPinned: Bool?
    /// aliases: alias tự tạo -> account (`howl <p> alias add`).
    let aliases: [String: String]?
    var accounts: [Account]
}

/// ConfigField: một key phổ biến của provider config (`howl <p> config fields`).
struct ConfigField: Decodable, Identifiable {
    var id: String { key }
    let key: String
    let label: String
    let type: String
    let options: [String]?
    let info: String
    let value: String
}

struct ConfigFile: Decodable {
    let path: String
    let sha256: String
    let format: String
    let content: String
}

struct HowlError: LocalizedError {
    let message: String
    var errorDescription: String? { message }
}

/// Howl: chạy binary `howl` (mọi logic ở CLI, ADR 0001). App mở từ Finder không có PATH của shell nên tự dựng PATH.
enum Howl {
    static let home = NSHomeDirectory()
    static let searchPath = ["\(home)/.local/bin", "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"]
    static var binary: String? {
        searchPath.map { "\($0)/howl" }.first { FileManager.default.isExecutableFile(atPath: $0) }
    }

    static func run(_ args: [String], stdin: String? = nil) async throws -> String {
        guard let bin = binary else { throw HowlError(message: "không tìm thấy howl trong \(searchPath.joined(separator: ", "))") }
        return try await withCheckedThrowingContinuation { cont in
            DispatchQueue.global(qos: .userInitiated).async {
                let p = Process()
                p.executableURL = URL(fileURLWithPath: bin)
                p.arguments = args
                var env = ProcessInfo.processInfo.environment
                env["PATH"] = (searchPath + [env["PATH"] ?? ""]).joined(separator: ":")
                env["NO_COLOR"] = "1"
                p.environment = env
                let out = Pipe(), err = Pipe(), inp = Pipe()
                p.standardOutput = out
                p.standardError = err
                p.standardInput = inp
                do { try p.run() } catch { cont.resume(throwing: error); return }
                inp.fileHandleForWriting.write(Data((stdin ?? "").utf8))
                try? inp.fileHandleForWriting.close()
                var errData = Data()
                let errDone = DispatchSemaphore(value: 0)
                DispatchQueue.global().async { errData = err.fileHandleForReading.readDataToEndOfFile(); errDone.signal() }
                let outData = out.fileHandleForReading.readDataToEndOfFile()
                errDone.wait()
                p.waitUntilExit()
                let o = String(decoding: outData, as: UTF8.self)
                if p.terminationStatus == 0 {
                    cont.resume(returning: o)
                } else {
                    var m = String(decoding: errData, as: UTF8.self).trimmingCharacters(in: .whitespacesAndNewlines)
                    if m.hasPrefix("howl: ") { m.removeFirst(6) }
                    cont.resume(throwing: HowlError(message: m.isEmpty ? "howl exit \(p.terminationStatus)" : m))
                }
            }
        }
    }

    static func decode<T: Decodable>(_ type: T.Type, _ s: String) throws -> T {
        let d = JSONDecoder()
        d.dateDecodingStrategy = .custom { dec in
            let s = try dec.singleValueContainer().decode(String.self)
            let f = ISO8601DateFormatter()
            for opts: ISO8601DateFormatter.Options in [[.withInternetDateTime, .withFractionalSeconds], [.withInternetDateTime]] {
                f.formatOptions = opts
                if let date = f.date(from: s) { return date }
            }
            throw DecodingError.dataCorrupted(.init(codingPath: dec.codingPath, debugDescription: "ngày lỗi: \(s)"))
        }
        return try d.decode(type, from: Data(s.utf8))
    }
}
