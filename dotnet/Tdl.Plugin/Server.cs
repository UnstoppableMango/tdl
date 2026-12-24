using System.Diagnostics;
using Tdl.Plugin.V1;

namespace Tdl.Plugin;

/// <summary>Serves a backend as a plugin.</summary>
public static class Server
{
	/// <summary>
	/// Runs backends over standard input and output, reading requests until
	/// the stream ends, and returns the process's exit code. A plugin's Main
	/// is this and nothing else. A plugin serving several backends lists them
	/// all, and each connection is served by the one its handshake names
	/// (see <see cref="Serve"/>).
	/// </summary>
	public static int Run(params IBackend[] backends)
	{
		try
		{
			using var stdin = Console.OpenStandardInput();
			using var stdout = Console.OpenStandardOutput();
			Serve(backends, new Conn(stdin, stdout));
			return 0;
		}
		catch (Exception e)
		{
			// A backend that throws cannot answer; tdl reports what it wrote.
			Console.Error.WriteLine("plugin: " + e.Message);
			return 1;
		}
	}

	/// <summary>
	/// Serves one connection: the handshake, then requests until the stream
	/// ends. A refused handshake is answered and then thrown.
	/// </summary>
	/// <remarks>
	/// The backend is chosen once, at the handshake: the one whose
	/// <see cref="Description.Name"/> is the handshake's target; with no
	/// target, from a host built before the field, the only backend, or the
	/// one named by the executable, tdl-gen-&lt;name&gt;. Any other target is
	/// refused, naming the targets served. The rest of the connection is that
	/// backend's alone.
	/// </remarks>
	public static void Serve(IReadOnlyList<IBackend> backends, Conn conn)
	{
		Distinct(backends);
		var hello = conn.Recv(Handshake.Parser) ?? throw new EndOfStreamException("the stream ended before the handshake");

		IBackend? backend = null;
		var refusal = Incompatible(hello);
		if (refusal is null)
		{
			// Under Native AOT, GetCommandLineArgs()[0] is the name the process
			// was started under; ProcessPath resolves a link to the shared one.
			(backend, refusal) = Choose(backends, hello.Target, Environment.GetCommandLineArgs()[0]);
		}
		var desc = backend?.Describe();
		if (desc is not null && hello.Mode == Mode.Import && (backend is not IImporter || !desc.Reverse))
		{
			refusal = desc.Name + " does not import; it generates only";
		}
		if (refusal is not null)
		{
			conn.Send(new HandshakeReply { Accepted = false, Refusal = refusal });
			throw new PluginException(refusal);
		}

		// Choose returns a backend whenever it returns no refusal.
		Debug.Assert(backend is not null && desc is not null);
		conn.Send(desc.Reply());

		if (hello.Mode == Mode.Import)
		{
			var importer = (IImporter)backend;
			while (conn.Recv(ImportRequest.Parser) is { } req)
			{
				conn.Send(importer.Import(req));
			}
			return;
		}

		// Several requests arrive only in a watch session with a backend that
		// declared reuse.
		while (conn.Recv(Request.Parser) is { } req)
		{
			conn.Send(backend.Generate(req));
		}
	}

	// Distinct refuses a plugin serving no backend, or two under one name,
	// since the handshake could never choose between them.
	static void Distinct(IReadOnlyList<IBackend> backends)
	{
		if (backends.Count == 0)
		{
			throw new PluginException("no backend to serve");
		}
		if (backends.GroupBy(b => b.Describe().Name).FirstOrDefault(g => g.Count() > 1) is { } twice)
		{
			throw new PluginException("two backends are named " + twice.Key);
		}
	}

	// Choose picks the backend a connection serves: the one named target, or
	// with no target the only one, or the one the executable is named for. It
	// says which targets it serves when none fits.
	internal static (IBackend? Backend, string? Refusal) Choose(IReadOnlyList<IBackend> backends, string target, string executable)
	{
		var want = target;
		if (want == "")
		{
			if (backends.Count == 1)
			{
				return (backends[0], null);
			}
			var name = OperatingSystem.IsWindows() ? Path.GetFileNameWithoutExtension(executable) : Path.GetFileName(executable);
			want = name.StartsWith("tdl-gen-", StringComparison.Ordinal) ? name["tdl-gen-".Length..] : name;
		}

		if (backends.FirstOrDefault(b => b.Describe().Name == want) is { } chosen)
		{
			return (chosen, null);
		}
		var names = backends.Select(b => b.Describe().Name).Order(StringComparer.Ordinal);
		return (null, $"serves {string.Join(", ", names)}; asked for {want}");
	}

	// Incompatible says what a plugin needed when it cannot read what the
	// host is about to send, or returns null when it can.
	static string? Incompatible(Handshake h)
	{
		if (h.FramingVersion != Conn.FramingVersion)
		{
			return $"framing version {h.FramingVersion} is not supported; this plugin speaks {Conn.FramingVersion}";
		}
		if (h.IrVersion != Conn.IrVersion)
		{
			return $"model version \"{h.IrVersion}\" is not supported; this plugin reads \"{Conn.IrVersion}\"";
		}
		return null;
	}
}
