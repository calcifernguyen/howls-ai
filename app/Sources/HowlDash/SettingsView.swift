import AppKit
import SwiftUI

struct SettingsView: View {
    @EnvironmentObject var store: Store

    var body: some View {
        TabView {
            ForEach(store.providers, id: \.self) { p in
                ProviderSettings(provider: p).tabItem { Text(p) }
            }
        }
        .frame(minWidth: 680, minHeight: 640)
    }
}

struct ProviderSettings: View {
    let provider: String
    @EnvironmentObject var store: Store
    @StateObject private var m = SettingsModel()

    private var status: ProviderStatus? { store.status[provider] }

    var body: some View {
        Form {
            if !m.message.isEmpty {
                Text(m.message).foregroundStyle(m.isError ? .red : .green).textSelection(.enabled)
            }
            Section("Account") {
                ForEach(status?.accounts ?? []) { a in
                    HStack {
                        VStack(alignment: .leading) {
                            Text(a.name).fontWeight(a.name == status?.default ? .semibold : .regular)
                            Text("\(a.email) · \(a.type)").font(.caption).foregroundStyle(.secondary)
                        }
                        Spacer()
                        if a.name == status?.default {
                            Text("default").font(.caption).foregroundStyle(.secondary)
                        } else {
                            Button("Đặt default") { act([provider, "default", a.name], "default = \(a.name)") }
                        }
                        Button("Chép lệnh đăng nhập") { copy(status?.capabilities.add == false ? "\(provider) login" : "howl \(provider) \(a.name)") }
                    }
                }
                if status?.capabilities.add == true {
                    HStack {
                        TextField("tên account mới", text: $m.newName)
                        Button("Thêm") { act([provider, "add", m.newName], "đã tạo \(m.newName); login bằng lệnh đã copy") { copy("howl \(provider) \(m.newName)"); m.newName = "" } }
                            .disabled(m.newName.isEmpty)
                    }
                }
                if status?.capabilities.api == true {
                    HStack {
                        TextField("API account", text: $m.apiName).frame(width: 120)
                        SecureField("API key", text: $m.apiKey)
                        TextField("base URL (trống = Anthropic)", text: $m.apiBase)
                        Button("Thêm API") {
                            act(["claude", "add-api", m.apiName], "đã lưu API account \(m.apiName)", stdin: "\(m.apiKey)\n\(m.apiBase)\n") {
                                m.apiKey = ""; m.apiName = ""; m.apiBase = ""
                            }
                        }
                        .disabled(m.apiName.isEmpty || m.apiKey.isEmpty)
                    }
                }
            }
            Section("Flags (gắn vào alias)") {
                HStack {
                    TextField("flags", text: $m.flags).font(.body.monospaced())
                    Button("Lưu") { act([provider, "flags", m.flags], "đã lưu flags; áp dụng ở shell mới qua eval \"$(howl \(provider) alias)\"") }
                }
            }
            Section("Provider config: \(m.configFile?.path ?? "")") {
                TextEditor(text: $m.config).font(.body.monospaced()).frame(minHeight: 220)
                HStack {
                    Button("Tải lại") { Task { await loadConfig() } }
                    Spacer()
                    Button("Lưu") { Task { await saveConfig() } }.disabled(m.configFile == nil || m.config == m.configFile?.content)
                }
            }
            if status?.capabilities.overlay == true {
                Section("Overlay theo account (secret hiện ********, giữ nguyên nếu không đổi)") {
                    Picker("Account", selection: $m.overlayAccount) {
                        ForEach(status?.accounts ?? []) { Text($0.name).tag($0.name) }
                    }
                    .onChange(of: m.overlayAccount) { Task { await loadOverlay() } }
                    TextEditor(text: $m.overlay).font(.body.monospaced()).frame(minHeight: 140)
                    HStack {
                        Spacer()
                        Button("Lưu overlay") { act(["claude", "overlay", "set", m.overlayAccount], "đã lưu overlay \(m.overlayAccount)", stdin: m.overlay) }
                            .disabled(m.overlayAccount.isEmpty)
                    }
                }
            }
        }
        .formStyle(.grouped)
        .task {
            m.flags = status?.flags ?? ""
            await loadConfig()
            if status?.capabilities.overlay == true, m.overlayAccount.isEmpty { m.overlayAccount = status?.default ?? "main" }
        }
        .onChange(of: status?.flags) { m.flags = status?.flags ?? m.flags }
    }

    private func show(_ text: String, error: Bool) {
        m.message = text
        m.isError = error
    }

    private func copy(_ s: String) {
        NSPasteboard.general.clearContents()
        NSPasteboard.general.setString(s, forType: .string)
        show("đã copy: \(s)", error: false)
    }

    /// act: chạy một lệnh howl, báo kết quả, refresh status.
    private func act(_ args: [String], _ ok: String, stdin: String? = nil, then: @escaping () -> Void = {}) {
        Task {
            do {
                _ = try await Howl.run(args, stdin: stdin)
                show(ok, error: false)
                then()
                await store.refresh()
            } catch {
                show(error.localizedDescription, error: true)
            }
        }
    }

    private func loadConfig() async {
        do {
            let c = try Howl.decode(ConfigFile.self, try await Howl.run([provider, "config", "get"]))
            m.configFile = c
            m.config = c.content
        } catch {
            show(error.localizedDescription, error: true)
        }
    }

    private func saveConfig() async {
        guard let c = m.configFile else { return }
        do {
            _ = try await Howl.run([provider, "config", "set", "--sha", c.sha256], stdin: m.config)
            show("đã lưu \(c.path) (bản cũ: .howl-bak-*)", error: false)
            await loadConfig()
        } catch {
            show(error.localizedDescription, error: true)
        }
    }

    private func loadOverlay() async {
        guard !m.overlayAccount.isEmpty else { return }
        do {
            m.overlay = try await Howl.run(["claude", "overlay", "get", m.overlayAccount])
        } catch {
            show(error.localizedDescription, error: true)
        }
    }
}

/// SettingsModel: state của một tab (CLT không có macro plugin cho @State nên dùng ObservableObject).
@MainActor
final class SettingsModel: ObservableObject {
    @Published var message = ""
    @Published var isError = false
    @Published var newName = ""
    @Published var apiName = ""
    @Published var apiKey = ""
    @Published var apiBase = ""
    @Published var flags = ""
    @Published var config = ""
    @Published var configFile: ConfigFile?
    @Published var overlayAccount = ""
    @Published var overlay = ""
}
