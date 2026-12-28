// Linke Spur: Verkehr, der Platz macht.
//
// Zusatz für AssettoServer v0.0.55-pre50. Dort bleibt jedes Auto für immer auf
// seiner Spur. Mit diesem Zusatz wechseln sie: von selbst, wenn sie hinter
// jemandem hängen, und sofort, wenn ein Spieler von hinten Lichthupe gibt.
//
// Lizenz wie AssettoServer selbst: GNU AGPL, Version 3 (oder neuer).
// Bauen: siehe bauen.sh daneben.

using System;
using System.Collections.Generic;
using System.IO;
using System.Numerics;
using System.Runtime.CompilerServices;
using System.Text.Json;
using System.Threading;
using System.Threading.Tasks;
using AssettoServer.Server;
using AssettoServer.Server.Ai;
using AssettoServer.Server.Ai.Splines;
using AssettoServer.Server.Configuration;
using AssettoServer.Server.Configuration.Extra;
using AssettoServer.Server.Plugin;
using AssettoServer.Shared.Network.Packets.Incoming;
using AssettoServer.Shared.Network.Packets.Outgoing;
using Autofac;
using Microsoft.Extensions.Hosting;
using Serilog;

[assembly: System.Runtime.Versioning.TargetFramework(".NETCoreApp,Version=v11.0")]
[assembly: System.Reflection.AssemblyVersion("1.8.0.0")]

namespace LinkeSpurVerkehr;

public class VerkehrModule : AssettoServerModule
{
    protected override void Load(ContainerBuilder builder)
    {
        builder.RegisterType<Verkehr>().AsSelf().As<IHostedService>().SingleInstance();
    }
}

// Der Server hält den Platz eines Autos auf seiner Linie in privaten Feldern.
internal static class Innen
{
    [UnsafeAccessor(UnsafeAccessorKind.Method, Name = "set_CurrentSplinePointId")]
    public static extern void Punkt(AiState s, int punkt);
    [UnsafeAccessor(UnsafeAccessorKind.Method, Name = "set_InitialMaxSpeed")]
    public static extern void Reisetempo(AiState s, float tempo);
    [UnsafeAccessor(UnsafeAccessorKind.Method, Name = "CalculateTangents")]
    public static extern void Tangenten(AiState s);
    [UnsafeAccessor(UnsafeAccessorKind.Field, Name = "_currentVecLength")]
    public static extern ref float Laenge(AiState s);
    [UnsafeAccessor(UnsafeAccessorKind.Field, Name = "_currentVecProgress")]
    public static extern ref float Weg(AiState s);
    [UnsafeAccessor(UnsafeAccessorKind.Field, Name = "_junctionEvaluator")]
    public static extern ref JunctionEvaluator Abzweige(AiState s);
    [UnsafeAccessor(UnsafeAccessorKind.Field, Name = "_indicator")]
    public static extern ref CarStatusFlags Blinker(AiState s);
    [UnsafeAccessor(UnsafeAccessorKind.Field, Name = "_nextJunctionId")]
    public static extern ref int NaechsterAbzweig(AiState s);
    [UnsafeAccessor(UnsafeAccessorKind.Field, Name = "_junctionPassed")]
    public static extern ref bool AbzweigVorbei(AiState s);
}

public sealed class Verkehr : IHostedService
{
    // Was sich der Zusatz zu einem Auto merkt.
    private sealed class Fahrer
    {
        public byte Leben;                  // zählt mit, wie oft der Server es neu gesetzt hat
        public long Gesehen;
        public Vector3 Linie, Ort;          // auf der Spurlinie, und wo es zu sehen ist
        public long Beginn;                 // laufender Schwenk zur Seite
        public float Dauer, Von, VonTempo, Nach, Laengs, Hoch, Neigung, Roll;
        public bool Schwenkt;
        public int Richtung;                // -1 nach links, 1 nach rechts
        public long BlinkerBis, HupeBis;
        public int BlinkerSeite;
        public int Vorhat;                  // Seite, die nach dem Blinken drankommt
        public long VorhatUm, Idee;
        public long PlatzAb, PlatzBis;      // Lichthupe von hinten
        public long AmRandBis;
        public float Reise;                 // so schnell will es fahren
        public float Faktor = 1, Grenze = float.MaxValue;
        public readonly Vector3[] Bald = new Vector3[3], Wohin = new Vector3[3];
        public float Phase, Weite;
    }

    private sealed class Spielerhupe
    {
        public long Zuletzt, Wunsch, Erledigt;
        public int Zahl;
    }

    private readonly ACServer _server;
    private readonly EntryCarManager _autos;
    private readonly SessionManager _uhr;
    private readonly ACServerConfiguration _cfg;
    private readonly AiSpline? _spuren;
    private readonly Dictionary<AiState, Fahrer> _fahrer = new();
    private readonly List<AiState> _alle = new();
    private readonly List<EntryCar> _spieler = new();
    private readonly Dictionary<EntryCar, Spielerhupe> _hupen = new();
    private readonly string? _datei = Environment.GetEnvironmentVariable("LINKESPUR_VERKEHR");
    private readonly bool _reden = Environment.GetEnvironmentVariable("LINKESPUR_VERKEHR_LOG") == "1";

    private bool _bereit;
    private int _fehler;
    private long _aufgeraeumt, _gelesen, _gefaedelt;
    private DateTime _stand;
    private bool _platz = true, _pendeln = true;
    private int _spurwechsel = 1;           // 0 nie, 1 manchmal, 2 oft

    public Verkehr(ACServer server, EntryCarManager autos, SessionManager uhr, ACServerConfiguration cfg, AiSpline? spuren = null)
    {
        _server = server;
        _autos = autos;
        _uhr = uhr;
        _cfg = cfg;
        _spuren = spuren;
    }

    public Task StartAsync(CancellationToken ende)
    {
        if (_spuren != null)
        {
            // AiUpdater hängt schon an diesem Ereignis und läuft deshalb zuerst.
            _server.Update += Takt;
            Log.Information("Linke Spur: Verkehr bereit");
        }
        return Task.CompletedTask;
    }

    public Task StopAsync(CancellationToken ende)
    {
        _server.Update -= Takt;
        return Task.CompletedTask;
    }

    // Ein Fehler hier darf den Server nie mitreißen: Nach zu vielen fährt der
    // Verkehr einfach wieder wie ohne Zusatz.
    private void Takt(ACServer sender, EventArgs args)
    {
        if (_fehler > 20) return;
        try
        {
            Schritt();
        }
        catch (Exception ex)
        {
            if (++_fehler == 1 || _fehler > 20) Log.Warning(ex, "Linke Spur: Verkehr");
        }
    }

    private void Schritt()
    {
        long jetzt = _uhr.ServerTimeMilliseconds;
        Einstellungen(jetzt);

        _alle.Clear();
        _spieler.Clear();
        foreach (var auto in _autos.EntryCars)
        {
            if (!_bereit)
            {
                _hupen[auto] = new Spielerhupe();
                auto.PositionUpdateReceived += Lichter;
            }
            if (auto.AiControlled) auto.GetInitializedStates(_alle);
            else if (auto.Client?.HasSentFirstUpdate == true) _spieler.Add(auto);
        }
        _bereit = true;

        foreach (var s in _alle) Merke(s, jetzt);
        foreach (var spieler in _spieler) Bitte(spieler, jetzt);
        if (jetzt - _gefaedelt >= 200)
        {
            _gefaedelt = jetzt;
            Faedle();
        }
        foreach (var s in _alle) Denke(s, _fahrer[s], jetzt);
        foreach (var s in _alle) Zeige(s, _fahrer[s], jetzt);

        if (jetzt - _aufgeraeumt > 10000)
        {
            _aufgeraeumt = jetzt;
            foreach (var (s, f) in _fahrer)
                if (jetzt - f.Gesehen > 10000) _fahrer.Remove(s);
        }
    }

    // Änderungen im Launcher gelten sofort, ohne Neustart.
    private void Einstellungen(long jetzt)
    {
        if (_datei == null || (_gelesen != 0 && jetzt - _gelesen < 2000)) return;
        _gelesen = jetzt;
        try
        {
            var stand = File.GetLastWriteTimeUtc(_datei);
            if (stand == _stand) return;
            using var json = JsonDocument.Parse(File.ReadAllText(_datei));
            var w = json.RootElement;
            if (w.TryGetProperty("platz", out var p)) _platz = p.GetBoolean();
            if (w.TryGetProperty("pendeln", out p)) _pendeln = p.GetBoolean();
            if (w.TryGetProperty("spurwechsel", out p)) _spurwechsel = p.GetInt32();
            _stand = stand;
        }
        catch (Exception)
        {
            // Der Launcher schreibt gerade. Beim nächsten Mal klappt es.
        }
    }

    private void Merke(AiState s, long jetzt)
    {
        if (!_fahrer.TryGetValue(s, out var f) || f.Leben != s.SpawnCounter)
        {
            f = new Fahrer
            {
                Leben = s.SpawnCounter,
                Idee = jetzt + Pause(false),
                Reise = s.InitialMaxSpeed,
                Phase = Random.Shared.NextSingle() * 6.28f,
                Weite = 0.05f + Random.Shared.NextSingle() * 0.13f
            };
            _fahrer[s] = f;
        }
        f.Gesehen = jetzt;
        f.Linie = s.Status.Position;
        var (quer, _) = Seite(f, jetzt);
        var (vorn, rechts) = Achsen(s.Status.Rotation.X);
        float rest = Rest(f, jetzt);
        f.Ort = f.Linie + rechts * quer + vorn * (f.Laengs * rest) + Vector3.UnitY * (f.Hoch * rest);
    }

    private long Pause(bool haengt)
    {
        if (haengt) return Random.Shared.Next(1500, 5000);
        return _spurwechsel >= 2 ? Random.Shared.Next(5000, 18000) : Random.Shared.Next(12000, 45000);
    }

    // Lichthupe -------------------------------------------------------------

    // Kommt aus dem Netzwerk-Teil des Servers, in einem anderen Faden.
    private void Lichter(EntryCar auto, in PositionUpdateIn neu)
    {
        const CarStatusFlags licht = CarStatusFlags.LightsOn | CarStatusFlags.HighBeamsOff;
        var anders = auto.Status.StatusFlag ^ neu.StatusFlag;
        if ((anders & (licht | CarStatusFlags.Horn)) == 0 || !_hupen.TryGetValue(auto, out var h)) return;
        long jetzt = _uhr.ServerTimeMilliseconds;
        if ((anders & CarStatusFlags.Horn) != 0 && (neu.StatusFlag & CarStatusFlags.Horn) != 0)
        {
            Volatile.Write(ref h.Wunsch, jetzt);
            return;
        }
        if ((anders & licht) == 0) return;
        if (jetzt - h.Zuletzt > 1200) h.Zahl = 0;
        h.Zuletzt = jetzt;
        // Einmal umschalten ist nur Licht an oder aus. Hin und zurück ist Lichthupe.
        if (++h.Zahl >= 2) Volatile.Write(ref h.Wunsch, jetzt);
    }

    private void Bitte(EntryCar spieler, long jetzt)
    {
        var h = _hupen[spieler];
        long wunsch = Volatile.Read(ref h.Wunsch);
        if (!_platz || wunsch == h.Erledigt) return;
        h.Erledigt = wunsch;
        if (jetzt - wunsch > 1000) return;
        var s = Vordermann(spieler);
        if (s == null) return;
        var f = _fahrer[s];
        if (jetzt < f.PlatzBis || jetzt < f.AmRandBis) return;
        f.PlatzAb = jetzt + Random.Shared.Next(150, 450);
        f.PlatzBis = jetzt + 6000;
        if (_reden) Log.Information("Linke Spur: Lichthupe für {Auto} ({Zeit})", s.EntryCar.SessionId, jetzt / 1000f);
    }

    private AiState? Vordermann(EntryCar spieler)
    {
        var ort = spieler.Status.Position;
        var tempo = spieler.Status.Velocity;
        float schnell = tempo.Length();
        var (vorn, rechts) = schnell > 3 ? Achsen(tempo) : Achsen(spieler.Status.Rotation.X);
        float weit = Math.Clamp(schnell * 2.2f, 40, 160);

        // Entlang der Spur schauen, sonst trifft es in Kurven das falsche Auto.
        var (punkt, abstand) = _spuren!.WorldToSpline(ort);
        if (punkt >= 0 && abstand < 9 && Vector3.Dot(_spuren.Operations.GetForwardVector(punkt), vorn) > 0)
        {
            var punkte = _spuren.Points;
            float weg = 0;
            for (int p = punkt; p >= 0 && weg < weit; weg += punkte[p].Length, p = punkte[p].NextId)
            {
                var s = _spuren.SlowestAiStates[p];
                if (s is { Initialized: true } && s.CurrentSplinePointId == p && _fahrer.TryGetValue(s, out var f)
                    && Vector3.Dot(f.Ort - ort, vorn) > 1) return s;
            }
        }

        AiState? bestes = null;
        float naechste = Math.Min(weit, 60);
        foreach (var s in _alle)
        {
            var hin = _fahrer[s].Ort - ort;
            float laengs = Vector3.Dot(hin, vorn);
            if (laengs < 1 || laengs > naechste || Math.Abs(hin.Y) > 4) continue;
            if (Math.Abs(Vector3.Dot(hin, rechts)) > 1.9f + laengs * 0.015f) continue;
            if (Vector3.Dot(s.Status.Velocity, vorn) < 0) continue;
            bestes = s;
            naechste = laengs;
        }
        return bestes;
    }

    // Entscheiden -----------------------------------------------------------

    private void Denke(AiState s, Fahrer f, long jetzt)
    {
        if (f.Schwenkt)
        {
            if (jetzt - f.Beginn >= f.Dauer) f.Schwenkt = false;
            else if (jetzt - f.Beginn < f.Dauer * 0.45f && f.Nach == 0 && Bedraengt(s, f)) Zurueck(s, f, jetzt);
            return;
        }

        if (f.AmRandBis != 0)
        {
            if (jetzt < f.AmRandBis) return;
            f.AmRandBis = 0;
            f.Faktor = 1;
            Schwenke(f, 0, 2500, jetzt);
            return;
        }

        if (jetzt < f.PlatzBis)
        {
            if (jetzt >= f.PlatzAb) MachPlatz(s, f, jetzt);
            return;
        }

        if (f.Vorhat != 0)
        {
            if (jetzt < f.VorhatUm) return;
            int seite = f.Vorhat;
            f.Vorhat = 0;
            f.Idee = jetzt + Pause(false);
            int ziel = Nachbar(s, seite, false, out _);
            if (ziel >= 0) Wechsle(s, f, ziel, seite, false, jetzt);
            else f.BlinkerBis = jetzt;
            return;
        }

        if (_spurwechsel <= 0) return;
        bool haengt = s.ClosestAiObstacleDistance is > 0 and < 45 && s.CurrentSpeed < f.Reise - 1.5f;
        if (haengt && f.Idee - jetzt > 5000) f.Idee = jetzt + Pause(true);
        if (jetzt < f.Idee || s.CurrentSpeed < 8) return;
        f.Idee = jetzt + Pause(false);
        if (!haengt && Random.Shared.Next(3) == 0) return;

        int erste = Random.Shared.Next(2) == 0 ? -1 : 1;
        foreach (int seite in new[] { erste, -erste })
        {
            if (Nachbar(s, seite, false, out _) < 0) continue;
            f.Vorhat = seite;
            f.VorhatUm = jetzt + Random.Shared.Next(1000, 2000);
            f.BlinkerSeite = seite;
            f.BlinkerBis = f.VorhatUm + 4000;
            return;
        }
    }

    private void MachPlatz(AiState s, Fahrer f, long jetzt)
    {
        if (s.CurrentSpeed < 3) return;
        int links = Nachbar(s, -1, true, out float luftLinks), rechts = Nachbar(s, 1, true, out float luftRechts);
        if (links >= 0 || rechts >= 0)
        {
            int seite = rechts < 0 || (links >= 0 && luftLinks > luftRechts) ? -1 : 1;
            f.PlatzBis = 0;
            f.Idee = jetzt + Pause(false) + 8000;
            Wechsle(s, f, seite < 0 ? links : rechts, seite, true, jetzt);
            return;
        }

        // Nur eine Spur in diese Richtung: an den Rand und vom Gas.
        var punkte = _spuren!.Points;
        ref readonly var p = ref punkte[s.CurrentSplinePointId];
        bool linksGleich = _spuren.Operations.IsSameDirection(p.Id, p.LeftId), rechtsGleich = _spuren.Operations.IsSameDirection(p.Id, p.RightId);
        if (linksGleich || rechtsGleich) return;       // besetzt, gleich noch einmal
        int rand = p.RightId >= 0 && p.LeftId < 0 ? -1 : 1;
        f.PlatzBis = 0;
        f.Faktor = 0.7f;
        f.AmRandBis = jetzt + 5500;
        f.BlinkerSeite = rand;
        f.BlinkerBis = jetzt + 3000;
        Schwenke(f, rand * 0.9f, 1400, jetzt);
        if (_reden) Log.Information("Linke Spur: {Auto} fährt an den Rand ({Zeit})", s.EntryCar.SessionId, jetzt / 1000f);
    }

    // Steht ein Spieler genau da, wo das Auto hin will?
    private bool Bedraengt(AiState s, Fahrer f)
    {
        var (vorn, rechts) = Achsen(s.Status.Rotation.X);
        foreach (var spieler in _spieler)
        {
            var hin = spieler.Status.Position - f.Ort;
            float quer = Vector3.Dot(hin, rechts) * f.Richtung;
            if (Math.Abs(Vector3.Dot(hin, vorn)) < 6.5f && quer is > 0.3f and < 3.3f && Math.Abs(hin.Y) < 3) return true;
        }
        return false;
    }

    private void Zurueck(AiState s, Fahrer f, long jetzt)
    {
        ref readonly var p = ref _spuren!.Points[s.CurrentSplinePointId];
        int seite = -f.Richtung, ziel = seite < 0 ? p.LeftId : p.RightId;
        if (ziel < 0 || !_spuren.Operations.IsSameDirection(p.Id, ziel) || !WegFrei(s, ziel) || !Luft(s, ziel, true, out _, false)) return;
        f.HupeBis = jetzt + 600;
        f.Idee = jetzt + Pause(false);
        Wechsle(s, f, ziel, seite, true, jetzt);
        f.BlinkerBis = jetzt;
    }

    // Der Punkt nebenan, wenn dort Platz ist, sonst -1.
    private int Nachbar(AiState s, int seite, bool eilig, out float luft)
    {
        luft = 0;
        ref readonly var p = ref _spuren!.Points[s.CurrentSplinePointId];
        int ziel = seite < 0 ? p.LeftId : p.RightId;
        if (ziel < 0 || !_spuren.Operations.IsSameDirection(p.Id, ziel) || !Erlaubt(s, ziel)) return -1;
        return WegFrei(s, ziel) && Luft(s, ziel, eilig, out luft, true) ? ziel : -1;
    }

    private bool Erlaubt(AiState s, int punkt)
    {
        var spuren = s.EntryCar.AiAllowedLanes;
        if (spuren == null) return true;
        ref readonly var p = ref _spuren!.Points[punkt];
        return (spuren.Contains(LaneSpawnBehavior.Middle) && p.LeftId >= 0 && p.RightId >= 0)
            || (spuren.Contains(LaneSpawnBehavior.Left) && p.LeftId < 0)
            || (spuren.Contains(LaneSpawnBehavior.Right) && p.RightId < 0);
    }

    // Laufen beide Spuren weit genug nebeneinander her, ohne Abzweig?
    private bool WegFrei(AiState s, int ziel)
    {
        var punkte = _spuren!.Points;
        float weit = s.CurrentSpeed * 3.5f + 40, a = 0, b = 0;
        int p = s.CurrentSplinePointId, q = ziel;
        while (b < weit)
        {
            if (punkte[q].NextId < 0 || punkte[q].JunctionStartId >= 0 || punkte[q].JunctionEndId >= 0) return false;
            b += punkte[q].Length;
            q = punkte[q].NextId;
            while (a < b)
            {
                if (punkte[p].NextId < 0) return false;
                a += punkte[p].Length;
                p = punkte[p].NextId;
            }
            float breit = Vector3.Distance(punkte[p].Position, punkte[q].Position);
            if (breit > 5.5f + punkte[p].Length + punkte[q].Length) return false;
        }
        return true;
    }

    private bool Luft(AiState s, int ziel, bool eilig, out float platz, bool spielerZaehlen)
    {
        platz = 0;
        var punkte = _spuren!.Points;
        float mindest = eilig ? 5 : 9, sekunden = eilig ? 1.3f : 2.6f;
        float vornFrei = Suche(true), hintenFrei = vornFrei < 0 ? -1 : Suche(false);
        if (vornFrei < 0 || hintenFrei < 0) return false;

        // Autos, die gerade selbst wechseln, sind woanders zu sehen, als ihre Linie sagt.
        var (vorn, rechts) = Achsen(s.Status.Rotation.X);
        var dort = punkte[ziel].Position;
        foreach (var a in _alle)
        {
            if (a == s) continue;
            var hin = _fahrer[a].Ort - dort;
            if (Math.Abs(hin.Y) < 4 && Math.Abs(Vector3.Dot(hin, vorn)) < 9 && Math.Abs(Vector3.Dot(hin, rechts)) < 1.8f) return false;
        }
        platz = Math.Min(vornFrei, 120) + Math.Min(hintenFrei, 40);
        return true;

        float Suche(bool nachVorn)
        {
            var linie = _spuren!.Points;
            float weg = 0, weit = nachVorn ? 120 : 160;
            int p = ziel;
            while (weg < weit)
            {
                int n = nachVorn ? linie[p].NextId : linie[p].PreviousId;
                var a = _spuren.SlowestAiStates[p];
                if (a is { Initialized: true } && a != s && a.CurrentSplinePointId == p)
                {
                    float abstand = weg - s.EntryCar.VehicleLengthPreMeters - a.EntryCar.VehicleLengthPostMeters;
                    float zu = nachVorn ? s.CurrentSpeed - a.CurrentSpeed : a.CurrentSpeed - s.CurrentSpeed;
                    if (abstand < mindest + Math.Max(0, zu) * sekunden) return -1;
                    return abstand;
                }
                if (n < 0) return weg;
                if (spielerZaehlen)
                {
                    foreach (var spieler in _spieler)
                    {
                        if (Neben(spieler.Status.Position, linie[p].Position, linie[n].Position) > 2.4f) continue;
                        float vs = spieler.Status.Velocity.Length();
                        float zu = nachVorn ? s.CurrentSpeed - vs : vs - s.CurrentSpeed;
                        if (weg - 4 < mindest + Math.Max(0, zu) * sekunden) return -1;
                    }
                }
                weg += nachVorn ? linie[p].Length : linie[n].Length;
                p = n;
            }
            return weg;
        }
    }

    // Einfädeln -------------------------------------------------------------

    // Wo zwei Spuren zusammenlaufen, sieht der Server die Autos der anderen
    // Spur nicht, und sie fahren ineinander. Hier lässt der hintere den
    // vorderen rein.
    private void Faedle()
    {
        foreach (var s in _alle)
        {
            var f = _fahrer[s];
            f.Grenze = float.MaxValue;
            Voraus(s, f);
        }
        for (int i = 0; i < _alle.Count; i++)
        {
            var a = _alle[i];
            var fa = _fahrer[a];
            for (int j = i + 1; j < _alle.Count; j++)
            {
                var b = _alle[j];
                var fb = _fahrer[b];
                var hin = fb.Ort - fa.Ort;
                if (Math.Abs(hin.X) > 45 || Math.Abs(hin.Z) > 45 || Math.Abs(hin.Y) > 3 || Vector3.Dot(fa.Wohin[0], fb.Wohin[0]) < 0.5f) continue;

                // Wie weit liegen ihre Wege auseinander, jetzt und gleich?
                float eng = float.MaxValue;
                for (int k = 0; k < 3; k++)
                {
                    var d = fb.Bald[k] - fa.Bald[k];
                    var v = fa.Wohin[k] + fb.Wohin[k];
                    if (v.LengthSquared() < 1) continue; // entgegengesetzt
                    v = Vector3.Normalize(v);
                    eng = Math.Min(eng, (d - v * Vector3.Dot(d, v)).Length());
                }
                if (eng > 2) continue;

                float voraus = Vector3.Dot(hin, Vector3.Normalize(fa.Wohin[0] + fb.Wohin[0]));
                bool bVorn = Math.Abs(voraus) < 0.5f ? a.EntryCar.SessionId > b.EntryCar.SessionId : voraus > 0;
                var (hinten, vorn) = bVorn ? (a, b) : (b, a);
                if (Hintereinander(hinten, vorn)) continue; // das kann der Server selbst
                float luft = Math.Abs(voraus) - hinten.EntryCar.VehicleLengthPreMeters - vorn.EntryCar.VehicleLengthPostMeters;
                float soll = 5 + hinten.CurrentSpeed * 0.7f;
                if (luft > soll) continue;
                float tempo = vorn.CurrentSpeed - (luft < 0 ? 5 : luft < soll * 0.5f ? 3 : luft < soll * 0.8f ? 1 : 0);
                var f = bVorn ? fa : fb;
                f.Grenze = Math.Min(f.Grenze, Math.Max(luft < 3 && vorn.CurrentSpeed < 1 ? 0 : 2, tempo));
            }
        }
    }

    // Wo ist es jetzt, in 1,2 und in 2,4 Sekunden, und wohin schaut es da?
    private void Voraus(AiState s, Fahrer f)
    {
        var punkte = _spuren!.Points;
        var weiter = Innen.Abzweige(s);
        f.Bald[0] = f.Ort;
        f.Wohin[0] = Achsen(s.Status.Rotation.X).Vorn;
        float weg = -Innen.Weg(s);
        int p = s.CurrentSplinePointId;
        for (int k = 1; k < 3; k++)
        {
            float ziel = Math.Max(s.CurrentSpeed, 4) * 1.2f * k;
            while (weg + punkte[p].Length < ziel)
            {
                int n = weiter.Next(p);
                if (n < 0) break;
                weg += punkte[p].Length;
                p = n;
            }
            var v = _spuren.Operations.GetForwardVector(p);
            f.Wohin[k] = v.LengthSquared() > 1e-6f ? Vector3.Normalize(v) : f.Wohin[k - 1];
            f.Bald[k] = punkte[p].Position + f.Wohin[k] * Math.Clamp(ziel - weg, 0, punkte[p].Length);
        }
    }

    private bool Hintereinander(AiState hinten, AiState vorn)
    {
        var punkte = _spuren!.Points;
        var weiter = Innen.Abzweige(hinten);
        float weg = 0;
        for (int p = hinten.CurrentSplinePointId; p >= 0 && weg < 60; weg += punkte[p].Length, p = weiter.Next(p))
            if (p == vorn.CurrentSplinePointId) return true;
        return false;
    }

    // Bewegen ---------------------------------------------------------------

    // Setzt das Auto sofort auf die Linie nebenan. Zu sehen ist davon nichts:
    // Der Abstand zur alten Stelle wird gemerkt und fließend abgebaut.
    private void Wechsle(AiState s, Fahrer f, int ziel, int seite, bool eilig, long jetzt)
    {
        var punkte = _spuren!.Points;
        var alt = f.Ort;
        var altDrehung = s.Status.Rotation;
        var (_, altTempo) = Seite(f, jetzt);
        int von = s.CurrentSplinePointId;

        for (int i = 0; i < 4 && punkte[ziel].PreviousId >= 0; i++) ziel = punkte[ziel].PreviousId;
        int bester = -1;
        float teil = 0, naechster = float.MaxValue;
        for (int i = 0, p = ziel; i < 9 && punkte[p].NextId >= 0; i++, p = punkte[p].NextId)
        {
            Vector3 a = punkte[p].Position, ab = punkte[punkte[p].NextId].Position - a;
            float t = Math.Clamp(Vector3.Dot(alt - a, ab) / Math.Max(0.01f, ab.LengthSquared()), 0, 0.999f);
            float d = Vector3.DistanceSquared(alt, a + ab * t);
            if (d < naechster) (bester, teil, naechster) = (p, t, d);
        }
        if (bester < 0) return;

        float laenge = Vector3.Distance(punkte[punkte[bester].NextId].Position, punkte[bester].Position);
        Innen.Abzweige(s).Clear();
        Innen.Punkt(s, bester);
        Innen.Laenge(s) = laenge;
        Innen.Weg(s) = teil * laenge;
        Innen.Blinker(s) = 0;
        Innen.NaechsterAbzweig(s) = -1;
        Innen.AbzweigVorbei(s) = false;
        Innen.Tangenten(s);
        s.Update();

        float mehr = _cfg.Extra.AiParams.RightLaneOffsetMs;
        if (mehr != 0) f.Reise += (punkte[bester].LeftId >= 0 ? mehr : 0) - (punkte[von].LeftId >= 0 ? mehr : 0);

        var (vorn, rechts) = Achsen(s.Status.Rotation.X);
        f.Linie = s.Status.Position;
        var rest = alt - f.Linie;
        f.Von = Vector3.Dot(rest, rechts);
        f.Laengs = Vector3.Dot(rest, vorn);
        f.Hoch = rest.Y;
        f.Neigung = altDrehung.Y - s.Status.Rotation.Y;
        f.Roll = altDrehung.Z - s.Status.Rotation.Z;
        f.VonTempo = altTempo;
        f.Nach = 0;
        f.Richtung = seite;
        f.Ort = alt;
        f.Beginn = jetzt;
        f.Schwenkt = true;
        float breit = Math.Abs(f.Von);
        float dauer = eilig ? Math.Clamp(breit * 0.75f, 1.8f, 3.2f) : Math.Clamp(breit * 1.15f, 3, 5);
        // Langsame Autos kommen nicht so schnell zur Seite.
        f.Dauer = 1000 * Math.Max(dauer, 1.5f * breit / Math.Max(1, 0.3f * s.CurrentSpeed));
        f.BlinkerSeite = seite;
        f.BlinkerBis = jetzt + (long)(f.Dauer * 0.7f);
        if (_reden) Log.Information("Linke Spur: {Auto} wechselt nach {Seite}{Eilig}, {Breit:F1} m in {Dauer:F1} s ({Zeit})", s.EntryCar.SessionId, seite < 0 ? "links" : "rechts", eilig ? " (eilig)" : "", breit, f.Dauer / 1000, jetzt / 1000f);
    }

    private static void Schwenke(Fahrer f, float nach, float dauer, long jetzt)
    {
        var (quer, tempo) = Seite(f, jetzt);
        (f.Von, f.VonTempo, f.Nach, f.Dauer, f.Beginn, f.Schwenkt) = (quer, tempo, nach, dauer, jetzt, true);
        f.Laengs = f.Hoch = f.Neigung = f.Roll = 0;
    }

    // Abstand zur Spurlinie nach rechts und wie schnell er sich ändert.
    private static (float Quer, float Tempo) Seite(Fahrer f, long jetzt)
    {
        float T = f.Dauer / 1000, t = (jetzt - f.Beginn) / 1000f;
        if (!f.Schwenkt || t >= T) return (f.Nach, 0);
        float x = t / T, x2 = x * x, x3 = x2 * x;
        return ((2 * x3 - 3 * x2 + 1) * f.Von + (x3 - 2 * x2 + x) * T * f.VonTempo + (3 * x2 - 2 * x3) * f.Nach,
            ((6 * x2 - 6 * x) * (f.Von - f.Nach) + (3 * x2 - 4 * x + 1) * T * f.VonTempo) / T);
    }

    private static float Rest(Fahrer f, long jetzt)
    {
        if (!f.Schwenkt || jetzt - f.Beginn >= f.Dauer) return 0;
        float x = (jetzt - f.Beginn) / f.Dauer;
        return 1 + x * x * (2 * x - 3);
    }

    private void Zeige(AiState s, Fahrer f, long jetzt)
    {
        var (quer, tempo) = Seite(f, jetzt);
        if (_pendeln && s.CurrentSpeed > 8)
        {
            // Niemand fährt genau auf der Linie.
            float w = 0.7f, winkel = jetzt / 1000f * w + f.Phase;
            quer += f.Weite * MathF.Sin(winkel);
            tempo += f.Weite * w * MathF.Cos(winkel);
        }
        float schnell = Math.Min(f.Reise * f.Faktor, f.Grenze);
        if (schnell != s.InitialMaxSpeed) Innen.Reisetempo(s, schnell);
        var status = s.Status;
        if (quer != 0 || tempo != 0)
        {
            var drehung = status.Rotation;
            var (vorn, rechts) = Achsen(drehung.X);
            float rest = Rest(f, jetzt);
            status.Position = f.Linie + rechts * quer + vorn * (f.Laengs * rest) + Vector3.UnitY * (f.Hoch * rest);
            status.Velocity += rechts * tempo;
            if (s.CurrentSpeed > 1) drehung.X += MathF.Atan2(tempo, s.CurrentSpeed);
            drehung.Y += f.Neigung * rest;
            drehung.Z += f.Roll * rest;
            status.Rotation = drehung;
        }
        if (jetzt < f.BlinkerBis) status.StatusFlag |= f.BlinkerSeite < 0 ? CarStatusFlags.IndicateLeft : CarStatusFlags.IndicateRight;
        if (jetzt < f.HupeBis) status.StatusFlag |= CarStatusFlags.Horn;
    }

    // Rechnen ---------------------------------------------------------------

    private static (Vector3 Vorn, Vector3 Rechts) Achsen(float drehung)
    {
        float x = MathF.Cos(drehung + MathF.PI / 2), z = MathF.Sin(drehung + MathF.PI / 2);
        return (new Vector3(x, 0, z), new Vector3(-z, 0, x));
    }

    private static (Vector3 Vorn, Vector3 Rechts) Achsen(Vector3 tempo)
    {
        float laenge = MathF.Sqrt(tempo.X * tempo.X + tempo.Z * tempo.Z);
        if (laenge < 0.001f) return (Vector3.UnitZ, -Vector3.UnitX);
        float x = tempo.X / laenge, z = tempo.Z / laenge;
        return (new Vector3(x, 0, z), new Vector3(-z, 0, x));
    }

    private static float Neben(Vector3 ort, Vector3 a, Vector3 b)
    {
        var ab = b - a;
        float t = Math.Clamp(Vector3.Dot(ort - a, ab) / Math.Max(0.01f, ab.LengthSquared()), 0, 1);
        return Vector3.Distance(ort, a + ab * t);
    }
}
