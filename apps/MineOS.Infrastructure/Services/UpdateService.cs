using System.Text.Json;
using Microsoft.Extensions.Configuration;
using Microsoft.Extensions.Logging;
using MineOS.Application.Dtos;
using MineOS.Application.Interfaces;

namespace MineOS.Infrastructure.Services;

public sealed class UpdateService : IUpdateService
{
    private const string DefaultChannel = "Stable";
    private const string DefaultDataDirectory = "data";
    private const string RequestFileName = "update-request.json";
    private const string StatusFileName = "update-status.json";

    private static readonly JsonSerializerOptions JsonOptions = new(JsonSerializerDefaults.Web);

    private readonly ISettingsService _settingsService;
    private readonly IConfiguration _configuration;
    private readonly ILogger<UpdateService> _logger;

    public UpdateService(
        ISettingsService settingsService,
        IConfiguration configuration,
        ILogger<UpdateService> logger)
    {
        _settingsService = settingsService;
        _configuration = configuration;
        _logger = logger;
    }

    public async Task<UpdateStatus> RequestUpdateAsync(string requestedBy, CancellationToken cancellationToken)
    {
        var current = await GetStatusAsync(cancellationToken);
        if (current.State is "pending" or "in_progress")
        {
            throw new InvalidOperationException("An update is already in progress.");
        }

        var channelSetting = await _settingsService.GetAsync(SettingsService.Keys.UpdateChannel, cancellationToken);
        var channel = string.IsNullOrWhiteSpace(channelSetting) ? DefaultChannel : channelSetting;

        var dataDirectory = ResolveDataDirectory(_configuration.GetConnectionString("Default"));
        Directory.CreateDirectory(dataDirectory);

        var requestedAt = DateTimeOffset.UtcNow;

        var request = new UpdateRequest(channel, requestedAt, requestedBy);
        WriteJsonAtomic(Path.Combine(dataDirectory, RequestFileName), request);

        var status = new UpdateStatus("pending", channel, "Update requested", requestedAt, null, null, null);
        WriteJsonAtomic(Path.Combine(dataDirectory, StatusFileName), status);

        _logger.LogInformation("Update requested by {RequestedBy} on channel {Channel}", requestedBy, channel);

        return status;
    }

    public Task<UpdateStatus> GetStatusAsync(CancellationToken cancellationToken)
    {
        var dataDirectory = ResolveDataDirectory(_configuration.GetConnectionString("Default"));
        var statusPath = Path.Combine(dataDirectory, StatusFileName);

        if (!File.Exists(statusPath))
        {
            return Task.FromResult(new UpdateStatus("idle", null, null, null, null, null, null));
        }

        try
        {
            var json = File.ReadAllText(statusPath);
            var status = JsonSerializer.Deserialize<UpdateStatus>(json, JsonOptions);
            if (status != null)
            {
                return Task.FromResult(status);
            }
        }
        catch (Exception ex) when (ex is IOException or JsonException)
        {
            _logger.LogWarning(ex, "Failed to read update status file at {StatusPath}", statusPath);
        }

        return Task.FromResult(new UpdateStatus("idle", null, null, null, null, null, null));
    }

    internal static string ResolveDataDirectory(string? connectionString)
    {
        if (string.IsNullOrWhiteSpace(connectionString))
        {
            return DefaultDataDirectory;
        }

        const string marker = "Data Source=";
        var index = connectionString.IndexOf(marker, StringComparison.OrdinalIgnoreCase);
        if (index < 0)
        {
            return DefaultDataDirectory;
        }

        var afterMarker = connectionString[(index + marker.Length)..];
        var semicolon = afterMarker.IndexOf(';');
        if (semicolon >= 0)
        {
            afterMarker = afterMarker[..semicolon];
        }

        var dataSource = afterMarker.Trim();
        if (string.IsNullOrWhiteSpace(dataSource))
        {
            return DefaultDataDirectory;
        }

        var directory = Path.GetDirectoryName(dataSource);
        return string.IsNullOrWhiteSpace(directory) ? DefaultDataDirectory : directory;
    }

    private static void WriteJsonAtomic<T>(string targetPath, T value)
    {
        var directory = Path.GetDirectoryName(targetPath) ?? DefaultDataDirectory;
        var tempPath = Path.Combine(directory, $".{Path.GetFileName(targetPath)}.{Guid.NewGuid():N}.tmp");

        var json = JsonSerializer.Serialize(value, JsonOptions);
        File.WriteAllText(tempPath, json);
        File.Move(tempPath, targetPath, overwrite: true);
    }

    private record UpdateRequest(string Channel, DateTimeOffset RequestedAt, string RequestedBy);
}
