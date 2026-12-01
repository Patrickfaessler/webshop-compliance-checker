import 'package:compliance_checker/api/api_client.dart';

/// In-memory ApiClient for widget tests.
class FakeApi implements ApiClient {
  FakeApi(
      {this.createError,
      List<ScanStatus>? statuses,
      this.findings,
      this.getError,
      this.ai = false})
      : _statuses = statuses ?? [];

  /// Whether the server offers the AI assistant (AI-4b).
  final bool ai;
  bool? createdAiAssistant;

  final ApiException? createError;
  final ApiException? getError;
  final List<ScanStatus> _statuses; // returned in order; the last one repeats
  final ScanFindings? findings;

  String? createdUrl;
  List<String>? createdAreas;
  bool? createdKeyboardAllPages;
  int? createdKeyboardMaxPresses;
  int getCalls = 0;
  int findingsCalls = 0; // FX-2e: editing a fix must not call the API

  @override
  Future<ScanStatus> createScan(String url, List<String> areas,
      {bool keyboardAllPages = false,
      int keyboardMaxPresses = 200,
      bool aiAssistant = false}) async {
    if (createError != null) throw createError!;
    createdAiAssistant = aiAssistant;
    createdUrl = url;
    createdAreas = areas;
    createdKeyboardAllPages = keyboardAllPages;
    createdKeyboardMaxPresses = keyboardMaxPresses;
    return statusOf('new123', 'queued');
  }

  @override
  Future<bool> aiAvailable() async => ai;

  @override
  Future<ScanStatus> getScan(String id) async {
    getCalls++;
    if (getError != null) throw getError!;
    final i =
        getCalls - 1 < _statuses.length ? getCalls - 1 : _statuses.length - 1;
    return _statuses[i];
  }

  @override
  Uri reportUri(String id, String ext) =>
      Uri.parse('http://api.test/api/scans/$id/report.$ext');

  /// Thrown by [getFindings] when set (e.g. an expired scan).
  ApiException? findingsError;

  @override
  Future<ScanFindings> getFindings(String id) async {
    findingsCalls++;
    if (findingsError != null) throw findingsError!;
    return findings ?? const ScanFindings(ruleResults: [], findings: []);
  }

  @override
  Uri cropUri(String scanId, String findingId) => Uri.parse(
      'http://api.test/api/scans/$scanId/findings/$findingId/crop.jpg');

  @override
  Uri afterUri(String scanId, String findingId) => Uri.parse(
      'http://api.test/api/scans/$scanId/findings/$findingId/after.jpg');
}

ScanStatus statusOf(
  String id,
  String status, {
  int? score,
  int done = 0,
  int total = 0,
  String? errorDe,
  DateTime? expiresAt,
  bool keyboardAllPages = false,
  int keyboardMaxPresses = 200,
  int keyboardPagesProbed = 0,
  String? shopSystem,
  List<String> notesDe = const [],
  AiReport? ai,
}) =>
    ScanStatus(
      id: id,
      status: status,
      pagesDone: done,
      pagesTotal: total,
      score: score,
      errorDe: errorDe,
      disclaimerDe: 'DISCLAIMER-VOM-SERVER',
      expiresAt: expiresAt,
      shopSystem: shopSystem,
      notesDe: notesDe,
      keyboardAllPages: keyboardAllPages,
      keyboardMaxPresses: keyboardMaxPresses,
      keyboardPagesProbed: keyboardPagesProbed,
      ai: ai,
      aiAssistant: ai != null,
    );
