import 'package:compliance_checker/api/api_client.dart';
import 'package:compliance_checker/main.dart';
import 'package:compliance_checker/screens/start_page.dart';
import 'package:compliance_checker/strings.dart';
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';

import 'fake_api.dart';

Future<void> openApp(WidgetTester tester, FakeApi api) async {
  // The start page is longer than the default 800×600 test view (A5 options); a ListView only builds what is visible.
  tester.view.physicalSize = const Size(900, 1600);
  tester.view.devicePixelRatio = 1;
  addTearDown(tester.view.reset);
  await tester.pumpWidget(App(api: api));
  await tester.pumpAndSettle();
}

void main() {
  group('StartPage', () {
    // Spec: F1
    test('normalizeUrl adds https for bare hosts', () {
      expect(normalizeShopUrl('www.shop.at'), 'https://www.shop.at');
      expect(normalizeShopUrl('  http://shop.at '), 'http://shop.at');
      expect(normalizeShopUrl('   '), '');
    });

    // Spec: F1 — empty input is refused with a German message, no request is made.
    testWidgets('empty URL shows an error and does not call the API',
        (tester) async {
      final api = FakeApi();
      await openApp(tester, api);
      await tester.tap(find.text('Jetzt prüfen'));
      await tester.pump();
      expect(
          find.text('Bitte die Adresse Ihres Shops eingeben.'), findsOneWidget);
      expect(api.createdUrl, isNull);
    });

    // Spec: F1 — at least one area is required.
    testWidgets('no area selected shows an error', (tester) async {
      await openApp(tester, FakeApi());
      await tester.enterText(find.byType(TextField).first, 'shop.at');
      await tester.tap(find.text('Barrierefreiheit (WCAG 2.1 AA)'));
      await tester.tap(find.text('Rechtliche Pflichtangaben (EU-Ebene)'));
      await tester.tap(find.text('Jetzt prüfen'));
      await tester.pump();
      expect(find.text('Bitte mindestens einen Prüfbereich auswählen.'),
          findsOneWidget);
    });

    // Spec: F1, F11 — submit creates the scan with normalized URL and opens /r/{id}.
    testWidgets('submit creates a scan and navigates to the result page',
        (tester) async {
      final api = FakeApi(statuses: [statusOf('new123', 'queued')]);
      await openApp(tester, api);
      await tester.enterText(find.byType(TextField).first, 'mein-shop.at');
      await tester.tap(find.text('Jetzt prüfen'));
      await tester.pump();
      await tester.pump();
      expect(api.createdUrl, 'https://mein-shop.at');
      expect(api.createdAreas, ['accessibility', 'legal']);
      expect(find.text('Prüfergebnis'), findsOneWidget);
      expect(
          find.text('Ihre Prüfung wartet in der Schlange …'), findsOneWidget);
      // leave the page so the polling timer is cancelled
      await tester.pumpWidget(const SizedBox());
    });

    // Spec: F1, A5-8 — the A5 all-pages option needs the accessibility area.
    testWidgets('keyboard option is disabled without accessibility',
        (tester) async {
      await openApp(tester, FakeApi());
      CheckboxListTile tile() =>
          tester.widget<CheckboxListTile>(find.widgetWithText(CheckboxListTile,
              'Gründliche Tastaturprüfung auf allen Seiten (dauert bis zu 10 Minuten)'));
      expect(tile().onChanged, isNotNull);
      await tester.tap(find.text('Barrierefreiheit (WCAG 2.1 AA)'));
      await tester.pump();
      expect(tile().onChanged, isNull);
    });

    // Spec: A5-8 — the Tab limit defaults to 200 and must be 50–1000.
    testWidgets('Tab limit is validated and sent with the all-pages option',
        (tester) async {
      final api = FakeApi(statuses: [statusOf('new123', 'queued')]);
      await openApp(tester, api);
      final presses = find.widgetWithText(TextField, 'Tab-Drücke pro Seite');
      expect(tester.widget<TextField>(presses).controller!.text, '200');
      await tester.enterText(find.byType(TextField).first, 'mein-shop.at');
      await tester.enterText(presses, '40');
      await tester.tap(find.text('Jetzt prüfen'));
      await tester.pump();
      expect(find.text('Bitte eine Zahl von 50 bis 1000 eingeben.'),
          findsOneWidget);
      expect(api.createdUrl, isNull);

      await tester.enterText(presses, '500');
      await tester.tap(find.text(
          'Gründliche Tastaturprüfung auf allen Seiten (dauert bis zu 10 Minuten)'));
      await tester.tap(find.text('Jetzt prüfen'));
      await tester.pump();
      await tester.pump();
      expect(api.createdKeyboardAllPages, isTrue);
      expect(api.createdKeyboardMaxPresses, 500);
      await tester.pumpWidget(const SizedBox());
    });

    // Spec: F1, A5-8 — without "Barrierefreiheit" the Tab limit is not used and does not block a legal-only scan.
    testWidgets('invalid Tab limit does not block a legal-only scan',
        (tester) async {
      final api = FakeApi(statuses: [statusOf('new123', 'queued')]);
      await openApp(tester, api);
      await tester.enterText(find.byType(TextField).first, 'mein-shop.at');
      await tester.enterText(
          find.widgetWithText(TextField, 'Tab-Drücke pro Seite'), '40');
      await tester.tap(find.text('Barrierefreiheit (WCAG 2.1 AA)'));
      await tester.tap(find.text('Jetzt prüfen'));
      await tester.pump();
      await tester.pump();
      expect(
          find.text('Bitte eine Zahl von 50 bis 1000 eingeben.'), findsNothing);
      expect(api.createdAreas, ['legal']);
      await tester.pumpWidget(const SizedBox());
    });

    // Spec: F1 / C-SSRF — a server problem title is shown to the user.
    testWidgets('API problem message is displayed', (tester) async {
      final api = FakeApi(
          createError: const ApiException(
              'Diese Adresse konnte nicht geprüft werden.',
              status: 400));
      await openApp(tester, api);
      await tester.enterText(find.byType(TextField).first, 'http://127.0.0.1');
      await tester.tap(find.text('Jetzt prüfen'));
      await tester.pump();
      await tester.pump();
      expect(find.text('Diese Adresse konnte nicht geprüft werden.'),
          findsOneWidget);
    });
  });

  group('ResultPage', () {
    Future<void> openResult(WidgetTester tester, FakeApi api) async {
      // the submit button sits below the default 800×600 view since the A5 options were added
      if (tester.view.devicePixelRatio != 1) {
        // not set by the test itself
        tester.view.physicalSize = const Size(900, 1600);
        tester.view.devicePixelRatio = 1;
        addTearDown(tester.view.reset);
      }
      await tester.pumpWidget(App(api: api));
      await tester.pumpAndSettle();
      // jump straight to a result by creating a scan
      await tester.enterText(find.byType(TextField).first, 'shop.at');
      await tester.tap(find.text('Jetzt prüfen'));
      await tester.pump();
      await tester.pump();
    }

    // Spec: F7, S-2, S-3, N3 — score, rule results, findings, disclaimer and wording.
    testWidgets('finished scan shows score, rules, findings, disclaimer',
        (tester) async {
      // A ListView only builds visible items, so use a tall viewport.
      tester.view.physicalSize = const Size(900, 3000);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final api = FakeApi(
        statuses: [
          statusOf('new123', 'done',
              score: 60, expiresAt: DateTime.utc(2026, 12, 5, 12))
        ],
        findings: const ScanFindings(
          ruleResults: [
            RuleResult(
                ruleId: 'A6',
                state: 'failed',
                decidedBy: 'structural',
                pagesAffected: 2),
            RuleResult(
                ruleId: 'A1',
                state: 'passed',
                decidedBy: 'structural',
                pagesAffected: 0),
            RuleResult(
                ruleId: 'R3',
                state: 'not_assessable',
                decidedBy: '',
                pagesAffected: 0),
          ],
          findings: [
            Finding(
                id: 'f1',
                ruleId: 'A6',
                severity: 'notice',
                url: 'https://shop.at/',
                summaryDe: 'Sprache fehlt.'),
          ],
        ),
      );
      await openResult(tester, api);
      await tester.pumpAndSettle();

      expect(find.text('Anteil bestandener automatischer Prüfungen'),
          findsOneWidget);
      expect(find.text('60 %'), findsOneWidget);
      expect(find.textContaining('keine Aussage über vollständige Konformität'),
          findsOneWidget);
      expect(find.text('A6 · Seitensprache angegeben'), findsOneWidget);
      expect(
          find.text('Nicht bestanden · 2 Seite(n) betroffen'), findsOneWidget);
      expect(find.text('Nicht automatisch beurteilbar'), findsOneWidget);
      expect(find.text('Gefundene Probleme (1)'), findsOneWidget);
      expect(find.text('Hinweis · A6 Seitensprache angegeben'), findsOneWidget);
      expect(find.text('Sprache fehlt.'), findsOneWidget);
      expect(find.text('DISCLAIMER-VOM-SERVER'), findsOneWidget);
      // ADR-6: nothing is stored; the page says so and offers the downloads
      final until = formatTimeDe(DateTime.utc(2026, 12, 5, 12));
      expect(find.textContaining("wird nicht gespeichert"), findsOneWidget);
      expect(find.textContaining("bis $until Uhr"), findsOneWidget);
      expect(find.text("Bericht als PDF"), findsOneWidget);
      expect(find.text("Daten als JSON"), findsOneWidget);
    });

    // Spec: RP-14 — the same element on several pages is one tile with the page count.
    testWidgets('repeated elements are grouped', (tester) async {
      tester.view.physicalSize = const Size(900, 3000);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      Finding f(String id, String url, String? group) => Finding(
          id: id,
          ruleId: 'A3',
          severity: 'critical',
          url: url,
          summaryDe: 'Suchfeld ohne Beschriftung',
          group: group);
      final api = FakeApi(
        statuses: [statusOf('new123', 'done', score: 50)],
        findings: ScanFindings(ruleResults: const [], findings: [
          f('g1', 'https://shop.at/', 'g1'),
          f('g2', 'https://shop.at/a', 'g1'),
          f('g3', 'https://shop.at/b', 'g1'),
          const Finding(
              id: 'x',
              ruleId: 'A6',
              severity: 'notice',
              url: 'https://shop.at/',
              summaryDe: 'Sprache fehlt.'),
        ]),
      );
      await openResult(tester, api);
      await tester.pumpAndSettle();
      expect(find.text('Gefundene Probleme (2 Elemente, 4 Fundstellen)'),
          findsOneWidget);
      expect(find.text('Suchfeld ohne Beschriftung'), findsOneWidget);
      expect(find.text('Gleiches Element auf 3 Seiten'), findsOneWidget);
    });

    // Spec: RP-6, A5-7 — the result page names the A5 mode and shows rule notes.
    testWidgets('A5 mode line and rule note', (tester) async {
      tester.view.physicalSize = const Size(900, 3000);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      final api = FakeApi(
        statuses: [
          statusOf('new123', 'done', score: 100, keyboardPagesProbed: 3)
        ],
        findings: const ScanFindings(ruleResults: [
          RuleResult(
              ruleId: 'A5',
              state: 'passed',
              decidedBy: 'structural',
              pagesAffected: 0,
              noteDe: 'Limit erreicht.'),
        ], findings: []),
      );
      await openResult(tester, api);
      await tester.pumpAndSettle();
      expect(
          find.text(
              'Tastaturprüfung: Stichprobe (3 Seiten), bis zu 200 Tab-Drücke pro Seite'),
          findsOneWidget);
      expect(find.text('Limit erreicht.'), findsOneWidget);
    });

    // Spec: S-1 — no score is shown as "nicht berechenbar", never as compliant.
    testWidgets('missing score reads "nicht berechenbar"', (tester) async {
      await openResult(tester, FakeApi(statuses: [statusOf('new123', 'done')]));
      await tester.pumpAndSettle();
      expect(find.text('nicht berechenbar'), findsOneWidget);
      expect(find.textContaining('%'), findsNothing);
    });

    // Spec: F7 — polling moves from running to done and stops.
    testWidgets('polls until the scan is done', (tester) async {
      final api = FakeApi(statuses: [
        statusOf('new123', 'running', done: 1, total: 4),
        statusOf('new123', 'done', score: 100),
      ]);
      await openResult(tester, api);
      expect(find.text('Ihr Shop wird geprüft …'), findsOneWidget);
      expect(find.text('1 von 4 Seiten geprüft'), findsOneWidget);

      await tester.pump(const Duration(seconds: 2));
      await tester.pump();
      expect(find.text('100 %'), findsOneWidget);

      final calls = api.getCalls;
      await tester.pump(const Duration(seconds: 6));
      expect(api.getCalls, calls,
          reason: 'polling must stop after the scan finished');
    });

    // Spec: F1 — failed scans show the German reason.
    testWidgets('failed scan shows the reason', (tester) async {
      await openResult(
          tester,
          FakeApi(statuses: [
            statusOf('new123', 'failed',
                errorDe: 'Die Startseite konnte nicht geladen werden.')
          ]));
      await tester.pumpAndSettle();
      expect(find.text('Die Prüfung ist fehlgeschlagen.'), findsOneWidget);
      expect(find.text('Die Startseite konnte nicht geladen werden.'),
          findsOneWidget);
    });

    // Spec: S-5, I1 — an information check is shown in its own block with its rows and a copyable example.
    testWidgets('info rule is shown as Hinweis block, not as a rule result',
        (tester) async {
      tester.view.physicalSize = const Size(900, 3000);
      tester.view.devicePixelRatio = 1;
      addTearDown(tester.view.reset);
      await openResult(
          tester,
          FakeApi(
            statuses: [statusOf('new123', 'done', score: 100)],
            findings: const ScanFindings(ruleResults: [
              RuleResult(
                  ruleId: 'I1',
                  state: 'info',
                  decidedBy: 'structural',
                  pagesAffected: 0,
                  noteDe: 'Kein Vorbehalt: KI-Bots dürfen auslesen.',
                  info: InfoReport(rows: [
                    InfoRow(
                        labelDe: 'KI-Training',
                        valueDe: 'gesperrt: GPTBot',
                        quoteDe: 'User-agent: GPTBot → Disallow: /'),
                  ], codes: [
                    InfoCode(
                        titleDe: 'robots.txt: nur Trainings-Bots sperren',
                        code: 'User-agent: GPTBot\nDisallow: /'),
                  ])),
            ], findings: []),
          ));
      await tester.pumpAndSettle();
      expect(find.text('Hinweise (keine Pflicht)'), findsOneWidget);
      expect(find.text('Kein Vorbehalt: KI-Bots dürfen auslesen.'),
          findsOneWidget);
      expect(find.text('KI-Training: gesperrt: GPTBot'), findsOneWidget);
      expect(find.text('User-agent: GPTBot → Disallow: /'), findsOneWidget);
      expect(find.text('Beispiel kopieren'), findsOneWidget);
      expect(find.text('Hinweis (keine Pflicht)'), findsNothing,
          reason: 'I1 must not appear in the rule list');
    });

    // Spec: C-6a, C-BOT — a blocked scan says why and shows no score.
    testWidgets('blocked scan shows the reason and stops polling',
        (tester) async {
      final api = FakeApi(statuses: [
        statusOf('new123', 'blocked',
            errorDe:
                'Die Seite lässt automatische Prüfungen nicht zu (Bot-Schutz: Cloudflare). Wir umgehen solche Sperren nicht.')
      ]);
      await openResult(tester, api);
      await tester.pumpAndSettle();
      expect(find.text('Diese Seite konnte nicht geprüft werden.'),
          findsOneWidget);
      expect(find.textContaining('Bot-Schutz: Cloudflare'), findsOneWidget);
      expect(find.textContaining('%'), findsNothing);
      final calls = api.getCalls;
      await tester.pump(const Duration(seconds: 6));
      expect(api.getCalls, calls, reason: 'blocked is a final state');
    });

    // Spec: C-6, C-6f — shop system and crawl hints are shown with the results.
    testWidgets('result shows shop system and crawl notes', (tester) async {
      await openResult(
          tester,
          FakeApi(statuses: [
            statusOf('new123', 'done',
                score: 80,
                shopSystem: 'WooCommerce',
                notesDe: ['Ein Cookie-Banner überdeckte die Seite (1 Seite).'])
          ]));
      await tester.pumpAndSettle();
      expect(find.text('Shopsystem: WooCommerce (automatisch erkannt)'),
          findsOneWidget);
      expect(find.text('Hinweise zur Prüfung'), findsOneWidget);
      expect(find.textContaining('Cookie-Banner überdeckte'), findsOneWidget);
    });

    // Spec: F11 — unknown or expired id.
    testWidgets('unknown scan shows the 404 message', (tester) async {
      await openResult(
        tester,
        FakeApi(
            statuses: [statusOf('x', 'queued')],
            getError: const ApiException('Diese Prüfung gibt es nicht (mehr).',
                status: 404)),
      );
      await tester.pumpAndSettle();
      expect(find.text('Diese Prüfung gibt es nicht (mehr).'), findsOneWidget);
    });
  });
}
