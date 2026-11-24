import Foundation
import SwiftUI

@MainActor
final class Store: ObservableObject {
    static let providers = ["claude", "gpt", "agy", "muse"]

    @Published var status: [String: ProviderStatus] = [:]
    @Published var updated: [String: Date] = [:]
    @Published var failure: [String: String] = [:]
    @Published var loading = false
    private var timer: Timer?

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
        await withTaskGroup(of: (String, ProviderStatus?, String?).self) { g in
            for p in Self.providers {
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
                    status[p] = s
                    updated[p] = Date()
                }
                failure[p] = err
            }
        }
        loading = false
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
