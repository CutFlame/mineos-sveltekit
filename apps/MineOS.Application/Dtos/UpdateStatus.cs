namespace MineOS.Application.Dtos;

public record UpdateStatus(
    string State,
    string? Channel,
    string? Message,
    DateTimeOffset? RequestedAt,
    DateTimeOffset? StartedAt,
    DateTimeOffset? FinishedAt,
    string? Error
);
