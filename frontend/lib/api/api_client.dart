/// Client for the REST contract in specs/08-api.yaml.
library;

import 'dart:convert';

import 'package:http/http.dart' as http;

import '../fix_template.dart';

class ScanStatus {
  const ScanStatus({
    required this.id,
    required this.status,
    required this.pagesDone,
    required this.pagesTotal,
    required this.score,
    required this.errorDe,
    required this.disclaimerDe,
    required this.expiresAt,
    this.keyboardAllPages = false,
    this.keyboardMaxPresses = 200,
    this.keyboardPagesProbed = 0,
    this.shopSystem,
    this.notesDe = const [],
    this.aiAssistant = false,
    this.ai,
  });

  final String id;
  final String
      status; // queued | running | done | incomplete | failed | blocked
  final int pagesDone;
  final int pagesTotal;
  final int? score;
  final String? errorDe;
  final String? disclaimerDe;
  final DateTime? expiresAt;

  /// A5 keyboard probe: mode "alle Seiten", Tab limit, pages with a keyboard result.
  final bool keyboardAllPages;
  final int keyboardMaxPresses;
  final int keyboardPagesProbed;

  /// C-6: detected shop system ("" / null = unknown) and German hints about the crawl.
  final String? shopSystem;
  final List<String> notesDe;

  /// AI assistant (specs/13-ai-assistant.md): requested for this scan, and its hints once finished (AI-3b).
  final bool aiAssistant;
  final AiReport? ai;

  bool get isFinished =>
      status == 'done' ||
      status == 'incomplete' ||
      status == 'failed' ||
      status == 'blocked';
  bool get hasResults => status == 'done' || status == 'incomplete';

  factory ScanStatus.fromJson(Map<String, dynamic> j) => ScanStatus(
        id: j['id'] as String,
        status: j['status'] as String,
        pagesDone: (j['pagesDone'] as num?)?.toInt() ?? 0,
        pagesTotal: (j['pagesTotal'] as num?)?.toInt() ?? 0,
        score: (j['score'] as num?)?.toInt(),
        errorDe: j['errorDe'] as String?,
        disclaimerDe: j['disclaimerDe'] as String?,
        expiresAt: j['expiresAt'] == null
            ? null
            : DateTime.tryParse(j['expiresAt'] as String),
        keyboardAllPages: (j['keyboardAllPages'] as bool?) ?? false,
        keyboardMaxPresses: (j['keyboardMaxPresses'] as num?)?.toInt() ?? 200,
        keyboardPagesProbed: (j['keyboardPagesProbed'] as num?)?.toInt() ?? 0,
        shopSystem: j['shopSystem'] as String?,
        notesDe: ((j['notesDe'] as List?) ?? const []).cast<String>(),
        aiAssistant: (j['aiAssistant'] as bool?) ?? false,
        ai: j['ai'] == null
            ? null
            : AiReport.fromJson(j['ai'] as Map<String, dynamic>),
      );
}

/// The AI assistant's hints, separate from rule results (AI-3b). Never changes state, findings or score.
class AiReport {
  const AiReport(
      {required this.status,
      this.noteDe,
      required this.disclaimerDe,
      this.hints = const [],
      this.checks = const []});

  final String status; // done | skipped | error
  final String? noteDe;
  final String disclaimerDe;
  final List<AiHint> hints;
  final List<AiCheck> checks;

  factory AiReport.fromJson(Map<String, dynamic> j) => AiReport(
        status: (j['status'] as String?) ?? '',
        noteDe: j['noteDe'] as String?,
        disclaimerDe: (j['disclaimerDe'] as String?) ?? '',
        hints: [
          for (final h in (j['hints'] as List?) ?? const [])
            AiHint.fromJson(h as Map<String, dynamic>),
        ],
        checks: [
          for (final c in (j['checks'] as List?) ?? const [])
            AiCheck.fromJson(c as Map<String, dynamic>),
        ],
      );
}

/// One hint with its quote (AI-2).
class AiHint {
  const AiHint(
      {required this.check,
      required this.checkNameDe,
      required this.url,
      this.text,
      required this.verdict,
      required this.verdictDe,
      required this.quote,
      required this.reasonDe,
      this.suggestionDe,
      this.missingDe = const []});

  final String check;
  final String checkNameDe;
  final String url;
  final String? text;
  final String verdict; // ok | doubtful | mismatch
  final String verdictDe;
  final String quote;
  final String reasonDe;
  final String? suggestionDe;
  final List<String> missingDe;

  factory AiHint.fromJson(Map<String, dynamic> j) => AiHint(
        check: (j['check'] as String?) ?? '',
        checkNameDe: (j['checkNameDe'] as String?) ?? '',
        url: (j['url'] as String?) ?? '',
        text: j['text'] as String?,
        verdict: (j['verdict'] as String?) ?? '',
        verdictDe: (j['verdictDe'] as String?) ?? '',
        quote: (j['quote'] as String?) ?? '',
        reasonDe: (j['reasonDe'] as String?) ?? '',
        suggestionDe: j['suggestionDe'] as String?,
        missingDe: ((j['missingDe'] as List?) ?? const []).cast<String>(),
      );
}

/// What happened to one check (AI-1c, AI-2b).
class AiCheck {
  const AiCheck(
      {required this.check,
      required this.checkNameDe,
      this.checked = 0,
      this.beyond = 0,
      this.notChecked = 0,
      this.unquoted = 0,
      this.skippedDe,
      this.error = false});

  final String check;
  final String checkNameDe;
  final int checked, beyond, notChecked, unquoted;
  final String? skippedDe;
  final bool error;

  factory AiCheck.fromJson(Map<String, dynamic> j) => AiCheck(
        check: (j['check'] as String?) ?? '',
        checkNameDe: (j['checkNameDe'] as String?) ?? '',
        checked: (j['checked'] as num?)?.toInt() ?? 0,
        beyond: (j['beyond'] as num?)?.toInt() ?? 0,
        notChecked: (j['notChecked'] as num?)?.toInt() ?? 0,
        unquoted: (j['unquoted'] as num?)?.toInt() ?? 0,
        skippedDe: j['skippedDe'] as String?,
        error: (j['error'] as bool?) ?? false,
      );

  /// German line of what was and was not checked, as in the HTML report.
  String get linesDe => [
        if (checked > 0) '$checked geprüft',
        if (beyond > 0) '$beyond weitere nicht geprüft',
        if (notChecked > 0)
          '$notChecked ohne Bild oder aus Zeitgründen nicht geprüft',
        if (unquoted > 0) '$unquoted Antworten ohne passendes Zitat verworfen',
        if (error) 'Auswertung fehlgeschlagen',
        if (skippedDe != null && skippedDe!.isNotEmpty) skippedDe!,
      ].join(' · ');
}

class RuleResult {
  const RuleResult(
      {required this.ruleId,
      required this.state,
      required this.decidedBy,
      required this.pagesAffected,
      this.noteDe,
      this.info});

  final String ruleId;
  final String
      state; // passed | failed | not_applicable | not_assessable | info
  final String decidedBy;
  final int pagesAffected;

  /// German note on the result, e.g. A5 limit reached (A5-7).
  final String? noteDe;

  /// Table and examples of an information check (S-5, I1); null for other rules.
  final InfoReport? info;

  factory RuleResult.fromJson(Map<String, dynamic> j) => RuleResult(
        ruleId: j['ruleId'] as String,
        state: j['state'] as String,
        decidedBy: (j['decidedBy'] as String?) ?? '',
        pagesAffected: (j['pagesAffected'] as num?)?.toInt() ?? 0,
        noteDe: j['noteDe'] as String?,
        info: j['info'] == null
            ? null
            : InfoReport.fromJson(j['info'] as Map<String, dynamic>),
      );
}

/// What an information check reports (S-5): rows and copyable examples.
class InfoReport {
  const InfoReport({this.rows = const [], this.codes = const []});

  final List<InfoRow> rows;
  final List<InfoCode> codes;

  factory InfoReport.fromJson(Map<String, dynamic> j) => InfoReport(
        rows: [
          for (final r in (j['rows'] as List?) ?? const [])
            InfoRow(
                labelDe: r['labelDe'] as String,
                valueDe: r['valueDe'] as String,
                quoteDe: r['quoteDe'] as String?),
        ],
        codes: [
          for (final c in (j['codes'] as List?) ?? const [])
            InfoCode(
                titleDe: c['titleDe'] as String,
                code: c['code'] as String,
                noteDe: c['noteDe'] as String?),
        ],
      );
}

class InfoRow {
  const InfoRow({required this.labelDe, required this.valueDe, this.quoteDe});
  final String labelDe;
  final String valueDe;
  final String? quoteDe;
}

class InfoCode {
  const InfoCode({required this.titleDe, required this.code, this.noteDe});
  final String titleDe;
  final String code;
  final String? noteDe;
}

/// A suggested fix (F8, D-3); [origin] is `template` or `ai`.
class FindingFix {
  const FindingFix(
      {required this.origin,
      required this.textDe,
      this.code,
      this.noteDe,
      this.after,
      this.template,
      this.whereDe});

  final String origin;
  final String textDe;
  final String? code;
  final String? noteDe;

  /// The snippet with the fix applied (FX-1b).
  final String? after;

  /// Adjustable form of the fix (FX-2a); null = fixed text.
  final FixTemplate? template;

  /// Where to change it in the shop system (FX-3).
  final String? whereDe;

  factory FindingFix.fromJson(Map<String, dynamic> j) => FindingFix(
        origin: (j['origin'] as String?) ?? 'template',
        textDe: (j['textDe'] as String?) ?? '',
        code: j['code'] as String?,
        noteDe: j['noteDe'] as String?,
        after: j['after'] as String?,
        template: j['template'] is Map<String, dynamic>
            ? FixTemplate.fromJson(j['template'] as Map<String, dynamic>)
            : null,
        whereDe: j['whereDe'] as String?,
      );
}

class Finding {
  const Finding(
      {required this.id,
      required this.ruleId,
      required this.severity,
      required this.url,
      required this.summaryDe,
      this.selector = '',
      this.snippet = '',
      this.sub,
      this.explanationDe = '',
      this.hasCrop = false,
      this.hasAfterCrop = false,
      this.group,
      this.fix});

  final String id;
  final String ruleId;
  final String severity; // critical | warning | notice
  final String url;
  final String summaryDe;

  /// Detail fields for the finding page (F8).
  final String selector;
  final String snippet;
  final String? sub;
  final String explanationDe;
  final bool hasCrop;
  final bool hasAfterCrop; // FX-1c

  /// Id of the group leader when the same element was found on several pages (RP-14); null = alone.
  final String? group;
  final FindingFix? fix;

  factory Finding.fromJson(Map<String, dynamic> j) => Finding(
        id: j['id'] as String,
        ruleId: j['ruleId'] as String,
        severity: j['severity'] as String,
        url: (j['url'] as String?) ?? '',
        summaryDe: (j['summaryDe'] as String?) ?? '',
        selector: (j['selector'] as String?) ?? '',
        snippet: (j['snippet'] as String?) ?? '',
        sub: j['sub'] as String?,
        explanationDe: (j['explanationDe'] as String?) ?? '',
        hasCrop: (j['hasCrop'] as bool?) ?? false,
        hasAfterCrop: (j['hasAfterCrop'] as bool?) ?? false,
        group: j['group'] as String?,
        fix: j['fix'] is Map<String, dynamic>
            ? FindingFix.fromJson(j['fix'] as Map<String, dynamic>)
            : null,
      );
}

class ScanFindings {
  const ScanFindings({required this.ruleResults, required this.findings});

  final List<RuleResult> ruleResults;
  final List<Finding> findings;

  factory ScanFindings.fromJson(Map<String, dynamic> j) => ScanFindings(
        ruleResults: [
          for (final r in (j['ruleResults'] as List? ?? const []))
            RuleResult.fromJson(r as Map<String, dynamic>)
        ],
        findings: [
          for (final f in (j['findings'] as List? ?? const []))
            Finding.fromJson(f as Map<String, dynamic>)
        ],
      );
}

/// A problem reported by the API; [titleDe] is a German user message.
class ApiException implements Exception {
  const ApiException(this.titleDe, {this.status});

  final String titleDe;
  final int? status;

  @override
  String toString() => 'ApiException($status): $titleDe';
}

abstract class ApiClient {
  /// [keyboardAllPages] and [keyboardMaxPresses] are the A5 options (A5-6, A5-8).
  /// [aiAssistant] asks for AI hints (AI-4a); the server ignores it without a key.
  Future<ScanStatus> createScan(String url, List<String> areas,
      {bool keyboardAllPages = false,
      int keyboardMaxPresses = 200,
      bool aiAssistant = false});
  Future<ScanStatus> getScan(String id);

  /// Whether the server offers the AI assistant (AI-4b); false on any error.
  Future<bool> aiAvailable();
  Future<ScanFindings> getFindings(String id);

  /// Download URL of the finished report; [ext] is `pdf` or `json` (F10, F13).
  Uri reportUri(String id, String ext);

  /// Screenshot crop around a finding's element (F8).
  Uri cropUri(String scanId, String findingId);

  /// The same area with the default fix applied (FX-1c).
  Uri afterUri(String scanId, String findingId);
}

const _apiBase =
    String.fromEnvironment('API_BASE', defaultValue: 'http://localhost:8080');

/// An empty API_BASE means "same origin": the server deployment serves the app and /api on one host (DEP-2).
String resolveApiBase(String configured, Uri page) =>
    configured.isEmpty ? page.origin : configured;

class HttpApiClient implements ApiClient {
  HttpApiClient({http.Client? client, String? baseUrl})
      : _http = client ?? http.Client(),
        _base = baseUrl ?? resolveApiBase(_apiBase, Uri.base);

  final http.Client _http;
  final String _base;

  @override
  Uri cropUri(String scanId, String findingId) =>
      Uri.parse('$_base/api/scans/$scanId/findings/$findingId/crop.jpg');

  @override
  Uri afterUri(String scanId, String findingId) =>
      Uri.parse('$_base/api/scans/$scanId/findings/$findingId/after.jpg');

  @override
  Future<ScanStatus> createScan(String url, List<String> areas,
      {bool keyboardAllPages = false,
      int keyboardMaxPresses = 200,
      bool aiAssistant = false}) async {
    final json = await _send(() => _http.post(
          Uri.parse('$_base/api/scans'),
          headers: {'Content-Type': 'application/json'},
          body: jsonEncode({
            'url': url,
            'areas': areas,
            'keyboardAllPages': keyboardAllPages,
            'keyboardMaxPresses': keyboardMaxPresses,
            if (aiAssistant) 'aiAssistant': true,
          }),
        ));
    return ScanStatus.fromJson(json);
  }

  @override
  Future<bool> aiAvailable() async {
    try {
      final j = await _send(() => _http.get(Uri.parse('$_base/api/config')));
      return (j['aiAssistant'] as bool?) ?? false;
    } catch (_) {
      return false;
    }
  }

  @override
  Future<ScanStatus> getScan(String id) async =>
      ScanStatus.fromJson(await _send(() =>
          _http.get(Uri.parse('$_base/api/scans/${Uri.encodeComponent(id)}'))));

  @override
  Uri reportUri(String id, String ext) =>
      Uri.parse('$_base/api/scans/${Uri.encodeComponent(id)}/report.$ext');

  @override
  Future<ScanFindings> getFindings(String id) async =>
      ScanFindings.fromJson(await _send(() => _http.get(
          Uri.parse('$_base/api/scans/${Uri.encodeComponent(id)}/findings'))));

  Future<Map<String, dynamic>> _send(
      Future<http.Response> Function() call) async {
    final http.Response resp;
    try {
      resp = await call();
    } catch (_) {
      throw const ApiException(
          'Der Server ist nicht erreichbar. Bitte später erneut versuchen.');
    }
    Map<String, dynamic>? body;
    try {
      body = jsonDecode(utf8.decode(resp.bodyBytes)) as Map<String, dynamic>;
    } catch (_) {
      body = null;
    }
    if (resp.statusCode >= 200 && resp.statusCode < 300 && body != null) {
      return body;
    }
    throw ApiException(
      (body?['title'] as String?) ??
          'Unerwarteter Fehler (${resp.statusCode}).',
      status: resp.statusCode,
    );
  }
}
