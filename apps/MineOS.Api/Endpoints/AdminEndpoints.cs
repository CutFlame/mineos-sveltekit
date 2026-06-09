using Microsoft.AspNetCore.Authorization;
using Microsoft.AspNetCore.Http;
using MineOS.Api.Middleware;
using MineOS.Application.Interfaces;

namespace MineOS.Api.Endpoints;

public static class AdminEndpoints
{
    public static RouteGroupBuilder MapAdminEndpoints(this RouteGroupBuilder api)
    {
        var admin = api.MapGroup("/admin")
            .RequireAuthorization(new AuthorizeAttribute { Roles = "admin" });

        admin.MapGet("/shell/ws",
                async (HttpContext context, IAdminShellSession shellSession, CancellationToken cancellationToken) =>
                {
                    if (!context.WebSockets.IsWebSocketRequest)
                    {
                        context.Response.StatusCode = StatusCodes.Status400BadRequest;
                        await context.Response.WriteAsync("WebSocket requests only.", cancellationToken);
                        return;
                    }

                    using var socket = await context.WebSockets.AcceptWebSocketAsync();
                    await shellSession.RunAsync(socket, cancellationToken);
                })
            .WithMetadata(new SkipApiKeyAttribute());

        admin.MapGet("/version",
                async (IVersionService versionService, CancellationToken cancellationToken) =>
                {
                    var versionInfo = await versionService.GetVersionInfoAsync(cancellationToken);
                    return Results.Ok(versionInfo);
                })
            .WithName("GetVersionInfo")
            .WithSummary("Get the current MineOS version and check for available updates");

        admin.MapPost("/update",
                async (IUpdateService updateService, HttpContext context, CancellationToken cancellationToken) =>
                {
                    var requestedBy = context.User.Identity?.Name ?? "admin";
                    try
                    {
                        var status = await updateService.RequestUpdateAsync(requestedBy, cancellationToken);
                        return Results.Accepted(value: status);
                    }
                    catch (InvalidOperationException ex)
                    {
                        return Results.Conflict(new { error = ex.Message });
                    }
                })
            .WithName("RequestUpdate")
            .WithSummary("Request a MineOS self-update via the host-side update watcher");

        admin.MapGet("/update/status",
                async (IUpdateService updateService, CancellationToken cancellationToken) =>
                {
                    var status = await updateService.GetStatusAsync(cancellationToken);
                    return Results.Ok(status);
                })
            .WithName("GetUpdateStatus")
            .WithSummary("Get the current MineOS self-update status");

        return api;
    }
}
