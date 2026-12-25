using System.IO.Compression;
using System.Security.Cryptography;
using System.Text.RegularExpressions;
using System.Windows;
using System.Windows.Media;
using System.Windows.Media.Imaging;
namespace PaleticaStudio.Core;

public static class Storage
{
    public static readonly JsonSerializerOptions Json=new(){WriteIndented=true,PropertyNameCaseInsensitive=true,Encoder=System.Text.Encodings.Web.JavaScriptEncoder.UnsafeRelaxedJsonEscaping,MaxDepth=64};
    public static List<string> Validate(Draft draft,EditorOptions options,RecipeCatalog catalog)
    {
        var issues=new List<string>();var rule=Difficulty.For(options.Number);
        if(Regex.IsMatch(options.Id,@"^(CON|PRN|AUX|NUL|COM[1-9]|LPT[1-9])$",RegexOptions.IgnoreCase))issues.Add("Этот ID зарезервирован Windows. Используйте другое имя.");
        if(options.Number<1)issues.Add("Номер уровня должен быть положительным.");
        if(!Regex.IsMatch(options.Id,@"^[A-Za-z0-9][A-Za-z0-9_-]{0,95}$"))issues.Add("ID: 1–96 латинских букв, цифр, дефисов или подчёркиваний; начало — буква или цифра.");
        if(draft.Palette.Count<2||draft.Palette.Count>rule.MaxColours)issues.Add($"Для этой картинки нужно от 2 до {rule.MaxColours} видимых оттенков.");
        if(draft.Regions.Count<1||draft.Regions.Count>254)issues.Add("Допустимо 1–254 векторные области.");
        foreach(var shade in draft.Palette)
        {
            if(!catalog.Contains(shade.Recipe))issues.Add($"{shade.Id}: рецепт не подтверждён таблицей или расчётом смешивания.");
            if(!rule.Allows(shade.Recipe,options.Number))issues.Add($"{shade.Id}: смесь выходит за пределы 2–5 красок и 30 порций.");
            var regions=draft.Regions.Where(r=>r.Colour==draft.Palette.IndexOf(shade)).ToArray();
            if(regions.Length==0)issues.Add($"{shade.Id}: у цвета нет областей.");
            if(!regions.Any(r=>r.Label!=null))issues.Add($"{shade.Id}: нет видимой метки. Уменьшите упрощение контуров.");
        }
        for(int i=0;i<draft.Palette.Count;i++)for(int j=0;j<i;j++)if(ColourScience.DeltaE(draft.Palette[i].Recipe.Lab,draft.Palette[j].Recipe.Lab)<=3)
            issues.Add($"{draft.Palette[j].Id} и {draft.Palette[i].Id}: оттенки слишком близки (ΔE ≤ 3). Выберите другую смесь или объедините их.");
        foreach(var r in draft.Regions)
        {
            if(!double.IsFinite(r.Angle)||!double.IsFinite(r.Width)||r.Width<=0)issues.Add($"{r.Id}: неверные настройки кисти.");
            if(r.Label is {Length:2} label)
            {
                var point=new Point(label[0],label[1]);var owner=draft.Regions.LastOrDefault(v=>v.Geometry!.Bounds.Contains(point)&&v.Geometry!.FillContains(point));
                if(owner?.Colour!=r.Colour)issues.Add($"{r.Id}: метка перекрыта другим цветом.");
            }
        }
        return issues.Distinct().ToList();
    }
    public static byte[] DrawingBytes(Draft draft)=>JsonSerializer.SerializeToUtf8Bytes(new{viewBox=new[]{0,0,1000,1000},regions=draft.Regions,lines=Array.Empty<object>()},Json);
    public static (byte[] Manifest,byte[] Drawing) Bundle(Draft draft,EditorOptions options,RecipeCatalog catalog)
    {
        var issues=Validate(draft,options,catalog);if(issues.Count>0)throw new InvalidOperationException(string.Join("\n",issues));
        var drawing=DrawingBytes(draft);if(drawing.Length>32*1024*1024)throw new InvalidOperationException("Файл рисунка превышает 32 МиБ. Увеличьте упрощение контуров или уменьшите детализацию и повторите расчёт.");
        var colours=draft.Palette.Select((s,i)=>new{id=s.Id,target=s.Hex,pigments=s.Recipe.Pigments,recipe=s.Recipe.Portions,regions=draft.Regions.Where(r=>r.Colour==i).Select(r=>r.Id).ToArray()}).ToArray();
        var level=new{id=options.Id,number=options.Number,image=new{url="images/"+options.Id+".json",sha256=Convert.ToHexString(SHA256.HashData(drawing)).ToLowerInvariant(),bytes=drawing.Length},colors=colours};
        return(JsonSerializer.SerializeToUtf8Bytes(new{schema=1,levels=new[]{level}},Json),drawing);
    }
    public static void ExportZip(string path,Draft draft,EditorOptions options,RecipeCatalog catalog)
    {
        var (manifest,drawing)=Bundle(draft,options,catalog);string full=Path.GetFullPath(path),temp=full+"."+Guid.NewGuid().ToString("N")+".tmp";
        try
        {
            using(var file=File.Create(temp))using(var zip=new ZipArchive(file,ZipArchiveMode.Create))
            {
                using(var entry=zip.CreateEntry("levels.json",CompressionLevel.Optimal).Open())entry.Write(manifest);
                using(var entry=zip.CreateEntry("images/"+options.Id+".json",CompressionLevel.Optimal).Open())entry.Write(drawing);
            }
            File.Move(temp,full,true);
        }
        finally{if(File.Exists(temp))File.Delete(temp);}
    }
    public static void ExportFolder(string path,Draft draft,EditorOptions options,RecipeCatalog catalog)
    {
        var (manifest,drawing)=Bundle(draft,options,catalog);path=Path.GetFullPath(path);
        if(Directory.Exists(path)&&Directory.EnumerateFileSystemEntries(path).Any())throw new IOException("Для экспорта выберите новую или пустую папку. Редактор не переписывает существующий каталог уровней.");
        Directory.CreateDirectory(path);Directory.CreateDirectory(Path.Combine(path,"images"));
        File.WriteAllBytes(Path.Combine(path,"images",options.Id+".json"),drawing);File.WriteAllBytes(Path.Combine(path,"levels.json"),manifest);
    }
    public static void SaveProject(string path,ProjectFile project)
    {
        var bytes=JsonSerializer.SerializeToUtf8Bytes(project,Json);if(bytes.Length>256L*1024*1024)throw new IOException("Проект превышает 256 МиБ. Используйте уменьшенную копию исходного изображения.");string temp=path+"."+Guid.NewGuid().ToString("N")+".tmp";
        try{File.WriteAllBytes(temp,bytes);File.Move(temp,path,true);}finally{if(File.Exists(temp))File.Delete(temp);}
    }
    public static ProjectFile LoadProject(string path)
    {
        if(new FileInfo(path).Length>256L*1024*1024)throw new FormatException("Проект превышает 256 МиБ.");
        var p=JsonSerializer.Deserialize<ProjectFile>(File.ReadAllBytes(path),Json)??throw new FormatException("Пустой проект.");
        if(p.Version!=1)throw new FormatException("Эта версия проекта не поддерживается.");
        void CheckOptions(EditorOptions o)
        {
            if(o==null||o.Number is <1 or >1000000||o.ColourCount is <2 or >50||o.SmoothIterations is <0 or >24||o.ContourTolerance is <0 or >2||!double.IsFinite(o.ContourTolerance)||o.MinArea is <0 or >800||!double.IsFinite(o.MinArea)||o.AnalysisSide is not (0 or 1024 or 1600 or 2048))throw new FormatException("Неверные настройки проекта.");
        }
        CheckOptions(p.Options);if(p.ActiveOptions!=null)CheckOptions(p.ActiveOptions);
        if(p.WorkSide!=0&&(p.WorkSide<3||(long)p.WorkSide*p.WorkSide>25_000_000||p.Labels.Length!=(long)p.WorkSide*p.WorkSide||p.Palette.Count is <1 or >50||p.Labels.Any(v=>v>=p.Palette.Count)))throw new FormatException("Неверная карта областей проекта.");
        if(p.Palette.Select(s=>s.Id).Distinct().Count()!=p.Palette.Count)throw new FormatException("Повторяются ID оттенков.");
        foreach(var s in p.Palette)RecipeCatalog.Validate(s.Recipe);foreach(var r in p.ImportedRecipes)RecipeCatalog.Validate(r);
        return p;
    }
    public static BitmapSource Render(Draft draft,int side=1000)
    {
        var visual=new DrawingVisual();using(var dc=visual.RenderOpen())
        {
            dc.DrawRectangle(System.Windows.Media.Brushes.White,null,new Rect(0,0,side,side));dc.PushTransform(new ScaleTransform(side/1000.0,side/1000.0));
            var brushes=draft.Palette.Select(s=>{var b=(SolidColorBrush)new BrushConverter().ConvertFromString(s.Hex)!;b.Freeze();return b;}).ToArray();
            foreach(var g in PreviewGeometry.Groups(draft))dc.DrawGeometry(brushes[g.Colour],null,g.Geometry);dc.Pop();
        }
        var bitmap=new RenderTargetBitmap(side,side,96,96,PixelFormats.Pbgra32);bitmap.Render(visual);bitmap.Freeze();return bitmap;
    }
}
