import SwiftUI

@main
struct Main {
    /// --check: refresh một lần, in kết quả rồi thoát (kiểm tra env khi mở từ Finder, không cần UI).
    static func main() async {
        guard CommandLine.arguments.contains("--check") else {
            HowlDashApp.main()
            return
        }
        let store = await Store(autoRefresh: false)
        await store.refresh()
        await MainActor.run {
            print("headline", store.headline)
            for p in store.providers {
                let s = store.status[p]
                print(p, "accounts:", s?.accounts.map(\.name) ?? [], "failure:", store.failure[p] ?? "-")
            }
        }
    }
}

struct HowlDashApp: App {
    @StateObject private var store = Store()

    var body: some Scene {
        // Cửa sổ dashboard: mở khi chạy app; đóng rồi bấm icon Dock để mở lại. Menu bar có thể bị tai thỏ che.
        Window("HowlDash", id: "dashboard") {
            PopoverView(width: 560, maxHeight: .infinity).environmentObject(store)
        }
        .defaultSize(width: 560, height: 760)

        MenuBarExtra {
            PopoverView().environmentObject(store)
        } label: {
            HStack(spacing: 3) {
                Image(systemName: "gauge.medium")
                Text(store.headline)
            }
        }
        .menuBarExtraStyle(.window)

        Settings {
            SettingsView().environmentObject(store)
        }
    }
}
