import AppKit.NSPasteboard
import CloudKit
import Combine
import CoreData
import Defaults
import Foundation
import Observation
import Security
import SwiftData

extension Notification.Name {
  static let historyAccountChanged = Notification.Name("Maccy.historyAccountChanged")
  static let historyCloudChanged = Notification.Name("Maccy.historyCloudChanged")
  static let historyItemEdited = Notification.Name("Maccy.historyItemEdited")
}

@MainActor
@Observable
final class Storage {
  static let shared = Storage()

  let container: ModelContainer
  var context: ModelContext { container.mainContext }
  var size: String {
    guard let size = try? url.resourceValues(forKeys: [.fileSizeKey]).allValues.first?.value as? Int64, size > 1 else {
      return ""
    }

    return ByteCountFormatter().string(fromByteCount: size)
  }

  private let url = URL.applicationSupportDirectory.appending(path: "Maccy/Storage.sqlite")

  // Changing this preference takes effect at the next launch. The running
  // model container retains its original configuration until then.
  let cloudSyncRequestedAtLaunch: Bool
  let cloudEnabled: Bool
  private let cloudIdentifier: String?
  private var accountStatus: CKAccountStatus?
  private var failedEvents: Set<NSPersistentCloudKitContainer.EventType> = []
  @ObservationIgnored private var subscriptions = Set<AnyCancellable>()

  var cloudStatus: String {
    func message(_ key: String, _ fallback: String) -> String {
      NSLocalizedString(key, tableName: "StorageSettings", value: fallback, comment: "")
    }

    guard cloudSyncRequestedAtLaunch else {
      return message("CloudOff", "Off. History stays on this Mac.")
    }
    guard cloudIdentifier != nil else {
      return message("CloudLocal", "Local only. This build lacks iCloud access.")
    }
    guard cloudEnabled else {
      return message("CloudUnavailable", "iCloud unavailable. Saving locally.")
    }
    guard let accountStatus else { return message("CloudChecking", "Checking iCloud…") }
    if accountStatus == .noAccount {
      return message("CloudNoAccount", "Sign in to iCloud to sync. Saving locally.")
    }
    guard accountStatus == .available, failedEvents.isEmpty else {
      return message("CloudPaused", "iCloud sync paused. Saving locally.")
    }
    return message("CloudReady", "Private iCloud sync enabled")
  }

  init() {
    // Keep the original store URL for existing histories and offline access.
    var config = ModelConfiguration(url: url, cloudKitDatabase: .none)

    #if DEBUG
    if AppDelegate.isTesting || History.isRunningUnitTests {
      config = ModelConfiguration(isStoredInMemoryOnly: true, cloudKitDatabase: .none)
    }
    #endif

    cloudSyncRequestedAtLaunch = Defaults[.privacySetupComplete] && Defaults[.cloudSyncConsent]
    #if MACCOPY_LOCAL
    // Ignore any previous opt-in without changing the other build's preference.
    cloudIdentifier = nil
    #else
    cloudIdentifier = cloudSyncRequestedAtLaunch && !config.isStoredInMemoryOnly ? Self.entitledContainer : nil
    #endif
    if let cloudIdentifier {
      #if DEBUG
      if CommandLine.arguments.contains("-initialize-cloudkit-schema") {
        do {
          try Self.initializeDevelopmentSchema(identifier: cloudIdentifier)
        } catch {
          NSLog("CloudKit development schema initialization failed: %@", error.localizedDescription)
        }
      }
      #endif
      let cloudConfig = ModelConfiguration(url: url, cloudKitDatabase: .private(cloudIdentifier))
      if let cloud = try? ModelContainer(for: HistoryItem.self, configurations: cloudConfig) {
        container = cloud
        cloudEnabled = true
        observeCloud(identifier: cloudIdentifier)
        return
      }
    }

    cloudEnabled = false
    do {
      container = try ModelContainer(for: HistoryItem.self, configurations: config)
    } catch let error {
      fatalError("Cannot load database: \(error.localizedDescription).")
    }
  }

  #if DEBUG
  // Opt-in, one-time provisioning for a new developer-owned container.
  // Use an empty store to keep real clipboard data out of schema setup.
  private static func initializeDevelopmentSchema(identifier: String) throws {
    let directory = URL.temporaryDirectory.appending(path: UUID().uuidString)
    try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
    defer { try? FileManager.default.removeItem(at: directory) }
    guard let model = NSManagedObjectModel.makeManagedObjectModel(for: [HistoryItem.self, HistoryItemContent.self])
    else { throw CocoaError(.persistentStoreInvalidType) }

    let description = NSPersistentStoreDescription(url: directory.appending(path: "Schema.sqlite"))
    description.shouldAddStoreAsynchronously = false
    description.cloudKitContainerOptions = NSPersistentCloudKitContainerOptions(containerIdentifier: identifier)
    let bootstrap = NSPersistentCloudKitContainer(name: "Schema", managedObjectModel: model)
    bootstrap.persistentStoreDescriptions = [description]
    bootstrap.loadPersistentStores { _, error in
      if let error { NSLog("Cannot open CloudKit schema store: %@", error.localizedDescription) }
    }
    let coordinator = bootstrap.persistentStoreCoordinator
    guard let store = coordinator.persistentStores.first else { throw CocoaError(.persistentStoreOpen) }
    defer { try? coordinator.remove(store) }
    try bootstrap.initializeCloudKitSchema()
  }
  #endif

  // CKContainer requires actual code-signing entitlements. Project settings
  // alone do not grant access to an unsigned or ad hoc build.
  private static var entitledContainer: String? {
    guard let task = SecTaskCreateFromSelf(nil), let bundleID = Bundle.main.bundleIdentifier else { return nil }
    func entitlement(_ key: String) -> [String] {
      SecTaskCopyValueForEntitlement(task, key as CFString, nil) as? [String] ?? []
    }
    let identifier = "iCloud.\(bundleID)"
    guard entitlement("com.apple.developer.icloud-services").contains("CloudKit"),
          entitlement("com.apple.developer.icloud-container-identifiers").contains(identifier) else { return nil }
    return identifier
  }

  private func observeCloud(identifier: String) {
    let center = NotificationCenter.default
    center.publisher(for: NSPersistentCloudKitContainer.eventChangedNotification)
      .receive(on: DispatchQueue.main)
      .sink { [weak self] notification in
        let key = NSPersistentCloudKitContainer.eventNotificationUserInfoKey
        guard let self, let event = notification.userInfo?[key] as? NSPersistentCloudKitContainer.Event,
              event.endDate != nil else { return }

        // A successful import doesn't resolve a failed export (e.g. quota).
        if event.succeeded {
          failedEvents.remove(event.type)
          if event.type == .import {
            center.post(name: .historyCloudChanged, object: self)
          }
        } else {
          failedEvents.insert(event.type)
        }
        if accountStatus != .available { checkAccount(identifier: identifier) }
      }
      .store(in: &subscriptions)

    center.publisher(for: .CKAccountChanged)
      .receive(on: DispatchQueue.main)
      .sink { [weak self] _ in
        self?.checkAccount(identifier: identifier)
        center.post(name: .historyAccountChanged, object: self)
      }
      .store(in: &subscriptions)
    checkAccount(identifier: identifier)
  }

  private func checkAccount(identifier: String) {
    Task {
      accountStatus = (try? await CKContainer(identifier: identifier).accountStatus()) ?? .couldNotDetermine
    }
  }

  func cleanupOrphanedContents() throws -> Int {
    // Content can arrive before its parent in a separate CloudKit import.
    guard !cloudEnabled else { return 0 }
    let descriptor = FetchDescriptor<HistoryItemContent>(
      predicate: #Predicate { $0.item == nil }
    )
    let count = try context.fetchCount(descriptor)
    guard count > 0 else {
      return 0
    }

    try context.delete(
      model: HistoryItemContent.self,
      where: #Predicate { $0.item == nil }
    )
    context.processPendingChanges()
    try context.save()

    return count
  }

  func removeUnpersistableContents() throws -> Int {
    let contents = try context.fetch(FetchDescriptor<HistoryItemContent>())
    let unwanted = contents.filter {
      !Clipboard.shared.isPersistable(NSPasteboard.PasteboardType($0.type))
    }

    guard !unwanted.isEmpty else {
      return 0
    }

    unwanted.forEach(context.delete)
    context.processPendingChanges()
    try context.save()

    return unwanted.count
  }

  // Titles stored before the sanitization in `HistoryItem.generateTitle()` may
  // contain scalars that hang CoreText on macOS 26. Such an item makes Maccy
  // spin at 100% CPU on every launch without ever drawing its window, so the
  // store has to be healed before the history is first rendered.
  // See https://github.com/p0deje/Maccy/issues/1520.
  func sanitizeTitles() throws -> Int {
    let items = try context.fetch(FetchDescriptor<HistoryItem>())
    var count = 0

    for item in items where item.title.containsScalarsUnsafeForTitleLayout {
      item.title = item.title.removingScalarsUnsafeForTitleLayout()
      count += 1
    }

    guard count > 0 else {
      return 0
    }

    context.processPendingChanges()
    try context.save()

    return count
  }
}
