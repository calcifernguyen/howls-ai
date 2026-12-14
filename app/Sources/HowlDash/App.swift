import AppKit
import SwiftUI

@main
struct Main {
    /// --check: refresh một lần, in kết quả rồi thoát (kiểm tra env khi mở từ Finder, không cần UI).
    static func main() async {
        if let i = CommandLine.arguments.firstIndex(of: "--snapshot"), i + 1 < CommandLine.arguments.count {
            let store = await Store(autoRefresh: false)
            await store.refresh()
            if CommandLine.arguments.contains("--snapshot-add") {
                await MainActor.run {
                    store.startAdding("claude")
                    store.addAPI = true
                    store.notice["gpt"] = ("đã tạo work. Đăng nhập bằng: howl gpt work", false)
                }
            }
            await snapshot(store, to: CommandLine.arguments[i + 1])
            return
        }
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
        Window("Howl's AI", id: "dashboard") {
            PopoverView(width: 560, maxHeight: .infinity).environmentObject(store)
        }
        .defaultSize(width: 560, height: 760)

        MenuBarExtra {
            PopoverView().environmentObject(store)
        } label: {
            Image(nsImage: menuBarImage(store.headline))
        }
        .menuBarExtraStyle(.window)

        Settings {
            SettingsView().environmentObject(store).preferredColorScheme(.light)
        }
    }
}

/// snapshot: render dashboard ra PNG không cần quyền chụp màn hình (kiểm tra giao diện).
@MainActor
func snapshot(_ store: Store, to path: String) {
    let view = VStack(spacing: 0) {
        Header()
        DashboardContent().padding(16)
    }
    .frame(width: 560)
    .background(Theme.bg)
    .environmentObject(store)
    .environment(\.colorScheme, .light)
    let r = ImageRenderer(content: view)
    r.scale = 2
    guard let img = r.nsImage, let tiff = img.tiffRepresentation,
          let png = NSBitmapImageRep(data: tiff)?.representation(using: .png, properties: [:]) else {
        print("snapshot lỗi")
        return
    }
    try? png.write(to: URL(fileURLWithPath: path))
    let bar = menuBarImage(store.headline)
    if let t = bar.tiffRepresentation, let p = NSBitmapImageRep(data: t)?.representation(using: .png, properties: [:]) {
        try? p.write(to: URL(fileURLWithPath: path.replacingOccurrences(of: ".png", with: "-menubar.png")))
    }
    print("OK", path)
}
