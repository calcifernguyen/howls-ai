import Foundation
import SwiftUI

@MainActor
final class Store: ObservableObject {
    @Published var providers = ["claude", "gpt", "agy", "muse"]
    @Published var status: [String: ProviderStatus] = [:]
    @Published var updated: [String: Date] = [:]
    @Published var failure: [String: String] = [:]
    @Published var loading = false
    @Published var lastRefresh: Date?
    private var timer: Timer?
    /// lastGood: thời điểm lấy được quota gần nhất của từng "provider/account".
    private var lastGood: [String: Date] = [:]

    init(autoRefresh: Bool = true) {
        guard autoRefresh else { return }
        Task { await refresh() }
        timer = Timer.scheduledTimer(withTimeInterval: 300, repeats: true) { [weak self] _ in
            Task { await self?.refresh() }
        }
    }

    /// refresh: 4 provider song song; provider lỗi giữ số cũ, ghi lỗi riêng.
    func refresh() async {
        loading = true
        if let out = try? await Howl.run(["providers"]) {
            let names = out.split(separator: "\n").map(String.init)
            if !names.isEmpty { providers = names }
        }
        await withTaskGroup(of: (String, ProviderStatus?, String?).self) { g in
            for p in providers {
                g.addTask {
                    do {
                        return (p, try Howl.decode(ProviderStatus.self, try await Howl.run([p, "status"])), nil)
                    } catch {
                        return (p, nil, error.localizedDescription)
                    }
                }
            }
            for await (p, s, err) in g {
                if let s {
                    status[p] = keepingStale(p, s)
                    updated[p] = Date()
                }
                failure[p] = err
            }
        }
        loading = false
        lastRefresh = Date()
    }

    /// keepingStale: account lỗi lần này (mạng, token...) giữ quota cũ kèm thời điểm lấy được.
    private func keepingStale(_ p: String, _ new: ProviderStatus) -> ProviderStatus {
        var s = new
        let now = Date()
        for i in s.accounts.indices {
            let key = "\(p)/\(s.accounts[i].name)"
            if s.accounts[i].quota != nil {
                lastGood[key] = now
            } else if let old = status[p]?.accounts.first(where: { $0.name == s.accounts[i].name })?.quota {
                s.accounts[i].quota = old
                s.accounts[i].staleSince = lastGood[key]
            }
        }
        return s
    }

    /// headline: % đã dùng cao nhất trong các window của default account mỗi provider.
    var headline: String {
        let used = status.values.flatMap { s in
            s.accounts.filter { $0.name == s.default }.flatMap { $0.quota?.windows ?? [] }.map(\.usedPercent)
        }
        guard let m = used.max() else { return "–" }
        return "\(Int(m.rounded()))%"
    }
}

func usedColor(_ used: Double) -> Color {
    used >= 80 ? .red : used >= 50 ? .orange : .green
}

let hourMinute: DateFormatter = {
    let f = DateFormatter()
    f.dateFormat = "HH:mm"
    return f
}()

let resetFormat: DateFormatter = {
    let f = DateFormatter()
    f.dateFormat = "EEE HH:mm"
    return f
}()
