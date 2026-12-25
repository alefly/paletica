using System.Diagnostics;
using System.Text.Json.Nodes;
using PaleticaStudio.Core;
namespace PaleticaStudio;

static class GitSelfTests
{
    public static async Task Run(string output,Draft draft,EditorOptions original,RecipeCatalog catalog,List<string> checks)
    {
        string root=Path.GetFullPath(Path.Combine(output,"git-tests"));Directory.CreateDirectory(root);string bare=Path.Combine(root,"origin.git"),seed=Path.Combine(root,"seed");Directory.CreateDirectory(seed);
        await Git(root,["init","--bare","--initial-branch=main",bare]);await Git(seed,["init","--initial-branch=main"]);
        await Git(seed,["config","user.name","Studio Test"]);await Git(seed,["config","user.email","studio@example.invalid"]);
        var options=original.Copy();options.Id="git_seed_001";options.Number=1;Storage.ExportFolder(Path.Combine(seed,"resources"),draft,options,catalog);File.WriteAllText(Path.Combine(seed,"notes.txt"),"Unrelated file\n");
        await Git(seed,["add","."]);await Git(seed,["commit","-m","Seed content"]);await Git(seed,["remote","add","origin",bare]);await Git(seed,["push","origin","main"]);
        string sessions=Path.Combine(root,"sessions");
        async Task<GitContentSession> Load(){var s=new GitContentSession(bare,sessions);await s.Load(CancellationToken.None);return s;}
        async Task<string> Send(GitContentSession s)=>await s.Publish("Studio Test","studio@example.invalid",CancellationToken.None);
        void Check(bool value,string name){if(!value)throw new InvalidOperationException(name);checks.Add(name);}
        async Task Reject(Func<Task> action,string name){try{await action();}catch{checks.Add(name);return;}throw new InvalidOperationException("Not rejected: "+name);}
        var session=await Load();string oldLevel=session.LevelData(options.Id).ToJsonString();byte[] oldImage=session.Drawing(session.Levels[0]);
        await session.PrepareArchive(options.Id,true,CancellationToken.None);Check(session.Prepared&&session.Levels[0].Archived,"Git archive has reviewable prepared changes");await Send(session);
        session=await Load();Check(session.Levels[0].Archived&&session.LevelData(options.Id).ToJsonString()==oldLevel&&session.Drawing(session.Levels[0]).SequenceEqual(oldImage),"Git archive preserves published recipes and exact image bytes");
        var added=options.Copy();added.Id="git_added_002";added.Number=2;var bundle=Storage.Bundle(draft,added,catalog);var export=new GitExport(bundle.Manifest,bundle.Drawing);
        await session.PrepareExport(export,CancellationToken.None);await Send(session);session=await Load();Check(session.Levels.Count==2&&session.Levels.Any(l=>l.Id==added.Id)&&session.LevelData(options.Id).ToJsonString()==oldLevel,"Git export appends level without changing old content");
        await Reject(()=>session.PrepareExport(export,CancellationToken.None),"Git duplicate id rejected");
        await session.PrepareArchive(options.Id,false,CancellationToken.None);await Send(session);session=await Load();Check(!session.Levels.Single(l=>l.Id==options.Id).Archived,"Git restore keeps original identity");
        var stale=session;await stale.PrepareArchive(options.Id,true,CancellationToken.None);var racer=await Load();await racer.PrepareArchive(added.Id,true,CancellationToken.None);string racingCommit=await Send(racer);
        await Reject(async()=>{await Send(stale);},"Git concurrent main update rejected without force push");Check((await Git(bare,["rev-parse","main"])).Trim()==racingCommit,"Git race preserves remote head");
        session=await Load();await session.PrepareArchive(options.Id,true,CancellationToken.None);File.WriteAllText(Path.Combine(session.Folder,"notes.txt"),"Foreign edit\n");await Reject(async()=>{await Send(session);},"Git unrelated file change blocks commit");
        session=await Load();await session.PrepareArchive(options.Id,true,CancellationToken.None);
        string hook=Path.Combine(bare,"hooks","pre-receive");File.WriteAllText(hook,"#!/bin/sh\nexit 1\n",new UTF8Encoding(false));
        await Reject(async()=>{await Send(session);},"Git rejected push retains prepared commit for retry");string firstCommit=session.Commit;Check(firstCommit.Length==40,"Git retry keeps local commit");File.Delete(hook);string retry=await Send(session);Check(retry==firstCommit&&(await Git(bare,["rev-parse","main"])).Trim()==firstCommit,"Git retry sends same commit once");
        // Simulate interruption after commit but before recording its hash.
        var interrupted=await Load();await interrupted.PrepareArchive(options.Id,false,CancellationToken.None);
        await Git(interrupted.Folder,["add","--","resources/levels.json"]);await Git(interrupted.Folder,["-c","user.name=Studio Test","-c","user.email=studio@example.invalid","commit","-m",interrupted.Summary]);
        string recoveryCommit=(await Git(interrupted.Folder,["rev-parse","HEAD"])).Trim();Check(await Send(interrupted)==recoveryCommit,"Git interruption after commit recovers without duplicate commit");
        File.WriteAllText(Path.Combine(output,"git-test-origin.txt"),bare);
    }
    static async Task<string> Git(string directory,string[] args)
    {
        var start=new ProcessStartInfo("git"){WorkingDirectory=directory,UseShellExecute=false,CreateNoWindow=true,RedirectStandardOutput=true,RedirectStandardError=true};foreach(string arg in args)start.ArgumentList.Add(arg);
        using var process=Process.Start(start)!;var output=process.StandardOutput.ReadToEndAsync();var error=process.StandardError.ReadToEndAsync();await process.WaitForExitAsync();string stdout=await output,stderr=await error;if(process.ExitCode!=0)throw new IOException(stderr);return stdout;
    }
}
